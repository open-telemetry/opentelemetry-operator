// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package controllers_test

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	k8sreconcile "sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/yaml"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	autoRBAC "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/controllers"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/collector"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
	"github.com/open-telemetry/opentelemetry-operator/internal/otelconfig"
)

// TestAutomaticRBACWithoutAuthorization reconciles collectors that have no authorization
// annotation, as collectors created before an upgrade.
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

	cfg := config.Config{
		CollectorImage:                    "default-collector",
		TargetAllocatorImage:              "default-ta-allocator",
		CollectorConfigMapEntry:           "collector.yaml",
		OperatorOpAMPBridgeConfigMapEntry: "remoteconfiguration.yaml",
		Internal: config.Internal{
			CreateClusterRBACPermissions: autoRBAC.Available,
		},
	}
	reconciler := createTestReconciler(t, t.Context(), cfg)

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
	clusterRoleExists := func(t *testing.T, name string) bool {
		getErr := k8sClient.Get(t.Context(), client.ObjectKey{Name: name}, &rbacv1.ClusterRole{})
		if apierrors.IsNotFound(getErr) {
			return false
		}
		require.NoError(t, getErr)
		return true
	}

	t.Run("a collector without a grant gets no ClusterRole", func(t *testing.T) {
		otelcol := createCollector(t, "no-grant")

		reconcileCachedCollector(t, reconciler, otelcol)

		assert.False(t, clusterRoleExists(t, naming.ClusterRole(otelcol.Name, otelcol.Namespace)))
	})

	t.Run("a grant made before the upgrade is kept until its ClusterRole is deleted", func(t *testing.T) {
		otelcol := createCollector(t, "existing-grant")
		// The earlier grant also holds a rule the configuration no longer requires, which the
		// reconcile removes, so the result shows that the operator kept and applied the role.
		role, binding := createGrantedClusterRBAC(t, reconciler, cfg, otelcol, append(slices.Clone(rules),
			rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"configmaps"}, Verbs: []string{"get"}}))

		reconcileCachedCollector(t, reconciler, otelcol)

		got := &rbacv1.ClusterRole{}
		require.NoError(t, k8sClient.Get(t.Context(), client.ObjectKeyFromObject(role), got))
		assert.ElementsMatch(t, rules, got.Rules)
		require.NoError(t, k8sClient.Get(t.Context(), client.ObjectKeyFromObject(binding), &rbacv1.ClusterRoleBinding{}))

		require.NoError(t, k8sClient.Delete(t.Context(), got))
		require.Eventually(t, func() bool {
			return apierrors.IsNotFound(reconciler.Get(t.Context(), client.ObjectKeyFromObject(role), &rbacv1.ClusterRole{}))
		}, 10*time.Second, 100*time.Millisecond)

		reconcileCachedCollector(t, reconciler, otelcol)

		assert.False(t, clusterRoleExists(t, role.Name))
	})
}

// createGrantedClusterRBAC creates the ClusterRole, with rules, and the ClusterRoleBinding that
// automatic RBAC granted the collector earlier, and waits until the reconciler's cache has them.
func createGrantedClusterRBAC(t *testing.T, reconciler *controllers.OpenTelemetryCollectorReconciler, cfg config.Config, otelcol *v1beta1.OpenTelemetryCollector, rules []rbacv1.PolicyRule) (*rbacv1.ClusterRole, *rbacv1.ClusterRoleBinding) {
	t.Helper()
	params := manifests.Params{Config: cfg, OtelCol: *otelcol, Log: logger}
	role, err := collector.ClusterRole(params)
	require.NoError(t, err)
	role.Rules = rules
	binding, err := collector.ClusterRoleBinding(params)
	require.NoError(t, err)
	for _, obj := range []client.Object{role, binding} {
		require.NoError(t, k8sClient.Create(t.Context(), obj))
		t.Cleanup(func() {
			_ = k8sClient.Delete(t.Context(), obj)
		})
	}
	require.Eventually(t, func() bool {
		return reconciler.Get(t.Context(), client.ObjectKeyFromObject(role), &rbacv1.ClusterRole{}) == nil &&
			reconciler.Get(t.Context(), client.ObjectKeyFromObject(binding), &rbacv1.ClusterRoleBinding{}) == nil
	}, 10*time.Second, 100*time.Millisecond)
	return role, binding
}

// reconcileCachedCollector reconciles the collector, retrying until the reconciler's cache has it,
// which the reconcile shows by adding the operator's finalizer. Before that, a reconcile finds no
// collector and does nothing.
func reconcileCachedCollector(t *testing.T, reconciler *controllers.OpenTelemetryCollectorReconciler, otelcol *v1beta1.OpenTelemetryCollector) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		_, reconcileErr := reconciler.Reconcile(t.Context(), k8sreconcile.Request{
			NamespacedName: types.NamespacedName{Name: otelcol.Name, Namespace: otelcol.Namespace},
		})
		require.NoError(c, reconcileErr)
		got := &v1beta1.OpenTelemetryCollector{}
		require.NoError(c, k8sClient.Get(t.Context(), client.ObjectKeyFromObject(otelcol), got))
		assert.Contains(c, got.Finalizers, "opentelemetrycollector.opentelemetry.io/finalizer")
	}, 10*time.Second, 100*time.Millisecond)
}

// TestAutomaticNamespacedRBACWithoutAuthorization reconciles a collector without an authorization
// annotation whose configuration requires a Role in a namespace.
func TestAutomaticNamespacedRBACWithoutAuthorization(t *testing.T) {
	ns, err := createRandomNamespace(t.Context(), k8sClient)
	require.NoError(t, err)

	configYaml := `
processors:
  k8sattributes:
    filter:
      namespace: ` + ns.Name + `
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

	cfg := config.Config{
		CollectorImage:                    "default-collector",
		TargetAllocatorImage:              "default-ta-allocator",
		CollectorConfigMapEntry:           "collector.yaml",
		OperatorOpAMPBridgeConfigMapEntry: "remoteconfiguration.yaml",
		Internal: config.Internal{
			CreateNamespacedRBACPermissions: autoRBAC.Available,
		},
	}
	reconciler := createTestReconciler(t, t.Context(), cfg)

	otelcol := &v1beta1.OpenTelemetryCollector{
		ObjectMeta: metav1.ObjectMeta{Name: "namespaced-grant", Namespace: ns.Name},
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Mode:   v1beta1.ModeDeployment,
			Config: otelConfig,
		},
	}
	require.NoError(t, k8sClient.Create(t.Context(), otelcol))
	t.Cleanup(func() {
		_ = k8sClient.Delete(t.Context(), otelcol)
	})

	params := manifests.Params{Config: cfg, OtelCol: *otelcol, Log: logger}
	roles, err := collector.Roles(params)
	require.NoError(t, err)
	require.Len(t, roles, 1)
	bindings, err := collector.RoleBindings(params)
	require.NoError(t, err)
	require.Len(t, bindings, 1)
	role, binding := roles[0], bindings[0]
	wantRules := slices.Clone(role.Rules)
	// The earlier grant also holds a rule the configuration no longer requires.
	role.Rules = append(role.Rules, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"configmaps"}, Verbs: []string{"get"}})
	for _, obj := range []client.Object{role, binding} {
		require.NoError(t, k8sClient.Create(t.Context(), obj))
		t.Cleanup(func() {
			_ = k8sClient.Delete(t.Context(), obj)
		})
	}
	require.Eventually(t, func() bool {
		return reconciler.Get(t.Context(), client.ObjectKeyFromObject(role), &rbacv1.Role{}) == nil &&
			reconciler.Get(t.Context(), client.ObjectKeyFromObject(binding), &rbacv1.RoleBinding{}) == nil
	}, 10*time.Second, 100*time.Millisecond)

	reconcileCachedCollector(t, reconciler, otelcol)

	got := &rbacv1.Role{}
	require.NoError(t, k8sClient.Get(t.Context(), client.ObjectKeyFromObject(role), got))
	assert.ElementsMatch(t, wantRules, got.Rules)
	require.NoError(t, k8sClient.Get(t.Context(), client.ObjectKeyFromObject(binding), &rbacv1.RoleBinding{}))

	require.NoError(t, k8sClient.Delete(t.Context(), got))
	require.Eventually(t, func() bool {
		return apierrors.IsNotFound(reconciler.Get(t.Context(), client.ObjectKeyFromObject(role), &rbacv1.Role{}))
	}, 10*time.Second, 100*time.Millisecond)

	reconcileCachedCollector(t, reconciler, otelcol)

	err = k8sClient.Get(t.Context(), client.ObjectKeyFromObject(role), &rbacv1.Role{})
	assert.True(t, apierrors.IsNotFound(err), "a deleted Role must not be recreated without an authorization annotation, got %v", err)
}
