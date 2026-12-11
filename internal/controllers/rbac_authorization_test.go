// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package controllers_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	authzv1 "k8s.io/api/authorization/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apiserver/pkg/authentication/serviceaccount"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
	k8sreconcile "sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/yaml"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	autoRBAC "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
	"github.com/open-telemetry/opentelemetry-operator/internal/otelconfig"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/version"
)

// TestAutomaticRBACWithoutAuthorization reconciles collectors that have no authorization
// annotation, as collectors created before an upgrade, against the API server's authorizer.
func TestAutomaticRBACWithoutAuthorization(t *testing.T) {
	configYaml := `
processors:
  k8sattributes:
receivers:
  otlp:
    protocols:
      grpc:
exporters:
  debug:
service:
  pipelines:
    traces:
      receivers: [otlp]
      processors: [k8sattributes]
      exporters: [debug]
`
	var otelConfig v1beta1.Config
	require.NoError(t, yaml.Unmarshal([]byte(configYaml), &otelConfig))
	rules, err := otelconfig.GetAllRbacRules(&otelConfig, logger)
	require.NoError(t, err)
	require.NotEmpty(t, rules)

	ns, err := createRandomNamespace(t.Context(), k8sClient)
	require.NoError(t, err)
	clientset, err := kubernetes.NewForConfig(restCfg)
	require.NoError(t, err)

	cfg := config.Config{
		CollectorImage:                    "default-collector",
		TargetAllocatorImage:              "default-ta-allocator",
		CollectorConfigMapEntry:           "collector.yaml",
		OperatorOpAMPBridgeConfigMapEntry: "remoteconfiguration.yaml",
		Internal: config.Internal{
			CreateClusterRBACPermissions: autoRBAC.Available,
		},
	}
	reconciler := createTestReconcilerWithReviewer(t, t.Context(), cfg, version.Get(), rbac.NewReviewer(clientset))

	createCollector := func(t *testing.T, name string) *v1beta1.OpenTelemetryCollector {
		otelcol := &v1beta1.OpenTelemetryCollector{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns.Name},
			Spec: v1beta1.OpenTelemetryCollectorSpec{
				Mode:   v1beta1.ModeDeployment,
				Config: *otelConfig.DeepCopy(),
			},
		}
		require.NoError(t, k8sClient.Create(t.Context(), otelcol))
		t.Cleanup(func() {
			_ = k8sClient.Delete(t.Context(), otelcol)
		})
		return otelcol
	}
	reconcileCollector := func(t *testing.T, otelcol *v1beta1.OpenTelemetryCollector) {
		_, reconcileErr := reconciler.Reconcile(t.Context(), k8sreconcile.Request{
			NamespacedName: types.NamespacedName{Name: otelcol.Name, Namespace: otelcol.Namespace},
		})
		require.NoError(t, reconcileErr)
	}
	serviceAccountCanListPods := func(t *testing.T, saName string) bool {
		review, reviewErr := clientset.AuthorizationV1().SubjectAccessReviews().Create(t.Context(), &authzv1.SubjectAccessReview{
			Spec: authzv1.SubjectAccessReviewSpec{
				User:               serviceaccount.MakeUsername(ns.Name, saName),
				ResourceAttributes: &authzv1.ResourceAttributes{Verb: "list", Resource: "pods"},
			},
		}, metav1.CreateOptions{})
		require.NoError(t, reviewErr)
		return review.Status.Allowed
	}
	clusterRoleExists := func(t *testing.T, name string) bool {
		getErr := k8sClient.Get(t.Context(), client.ObjectKey{Name: name}, &rbacv1.ClusterRole{})
		if apierrors.IsNotFound(getErr) {
			return false
		}
		require.NoError(t, getErr)
		return true
	}

	t.Run("a collector whose ServiceAccount holds nothing gets no ClusterRole", func(t *testing.T) {
		otelcol := createCollector(t, "no-grant")

		reconcileCollector(t, otelcol)

		assert.False(t, clusterRoleExists(t, naming.ClusterRole(otelcol.Name, otelcol.Namespace)))
	})

	t.Run("a grant made before the upgrade is kept until its ClusterRole is deleted", func(t *testing.T) {
		otelcol := createCollector(t, "existing-grant")
		saName := naming.ServiceAccount(otelcol.Name)
		role := &rbacv1.ClusterRole{
			ObjectMeta: metav1.ObjectMeta{Name: naming.ClusterRole(otelcol.Name, otelcol.Namespace)},
			Rules:      rules,
		}
		binding := &rbacv1.ClusterRoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: naming.ClusterRoleBinding(otelcol.Name, otelcol.Namespace)},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role.Name},
			Subjects:   []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Name: saName, Namespace: otelcol.Namespace}},
		}
		require.NoError(t, k8sClient.Create(t.Context(), role))
		require.NoError(t, k8sClient.Create(t.Context(), binding))
		t.Cleanup(func() {
			_ = k8sClient.Delete(t.Context(), binding)
			_ = k8sClient.Delete(t.Context(), role)
		})
		require.Eventually(t, func() bool { return serviceAccountCanListPods(t, saName) }, 10*time.Second, 100*time.Millisecond)

		reconcileCollector(t, otelcol)

		got := &rbacv1.ClusterRole{}
		require.NoError(t, k8sClient.Get(t.Context(), client.ObjectKeyFromObject(role), got))
		assert.ElementsMatch(t, rules, got.Rules)
		require.NoError(t, k8sClient.Get(t.Context(), client.ObjectKeyFromObject(binding), &rbacv1.ClusterRoleBinding{}))

		require.NoError(t, k8sClient.Delete(t.Context(), got))
		require.Eventually(t, func() bool { return !serviceAccountCanListPods(t, saName) }, 10*time.Second, 100*time.Millisecond)

		reconcileCollector(t, otelcol)

		assert.False(t, clusterRoleExists(t, role.Name))
	})
}
