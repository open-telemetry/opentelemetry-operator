// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package webhook_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admission/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	authv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	kubeTesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	autoRBAC "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
	"github.com/open-telemetry/opentelemetry-operator/internal/otelconfig"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/webhook"
)

var webhookTestKey = bytes.Repeat([]byte{0x3b}, rbac.MinAuthorizationKeyLen)

const operatorUsername = "system:serviceaccount:otel-operator-system:opentelemetry-operator-controller-manager"

type staticKeySource struct{ key []byte }

func (s staticKeySource) AuthorizationKey(context.Context) ([]byte, error) { return s.key, nil }

type failingKeySource struct{}

func (failingKeySource) AuthorizationKey(context.Context) ([]byte, error) {
	return nil, errors.New("secret unavailable")
}

// failingReviewer returns a Reviewer whose SubjectAccessReviews fail.
func failingReviewer() *rbac.Reviewer {
	c := fake.NewClientset()
	c.PrependReactor("create", "subjectaccessreviews", func(kubeTesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("apiserver unavailable")
	})
	return rbac.NewReviewer(c)
}

func rbacConfig(perm autoRBAC.Availability) config.Config {
	return config.Config{
		CollectorImage:       "default-collector",
		TargetAllocatorImage: "default-ta-allocator",
		Internal:             config.Internal{CreateClusterRBACPermissions: perm},
	}
}

func createCtx(user authenticationv1.UserInfo) context.Context {
	return admission.NewContextWithRequest(context.Background(), admission.Request{
		AdmissionRequest: admissionv1.AdmissionRequest{
			Operation: admissionv1.Create,
			UserInfo:  user,
		},
	})
}

func updateCtx(t *testing.T, user authenticationv1.UserInfo, old v1beta1.OpenTelemetryCollector) context.Context {
	t.Helper()
	raw, err := json.Marshal(&old)
	require.NoError(t, err)
	return admission.NewContextWithRequest(context.Background(), admission.Request{
		AdmissionRequest: admissionv1.AdmissionRequest{
			Operation: admissionv1.Update,
			UserInfo:  user,
			OldObject: runtime.RawExtension{Raw: raw},
		},
	})
}

// expectedStamp returns the stamp an authorized request sets on the collector.
func expectedStamp(t *testing.T, col *v1beta1.OpenTelemetryCollector) string {
	t.Helper()
	clusterRules, err := otelconfig.GetAllRbacRules(&col.Spec.Config, logr.Discard())
	require.NoError(t, err)
	nsRules, err := otelconfig.GetAllNamespacedRbacRules(&col.Spec.Config, logr.Discard())
	require.NoError(t, err)
	sa := col.Spec.ServiceAccount
	if sa == "" {
		sa = naming.ServiceAccount(col.Name)
	}
	return rbac.AuthorizedRulesHash(webhookTestKey, col.Namespace, sa, clusterRules, nsRules)
}

func newWebhook(cfg config.Config, reviewer *rbac.Reviewer) *webhook.CollectorWebhook {
	return webhook.NewCollectorWebhook(logr.Discard(), testScheme, cfg, reviewer, nil, nil, nil, nil).WithAuthorizationKey(staticKeySource{key: webhookTestKey})
}

func TestSetAuthorizationStamp(t *testing.T) {
	user := authenticationv1.UserInfo{Username: "alice"}
	// The operator's ServiceAccount, which the webhook reads when it is created.
	t.Setenv("NAMESPACE", "otel-operator-system")
	t.Setenv("SERVICE_ACCOUNT_NAME", "opentelemetry-operator-controller-manager")

	t.Run("authorized user on create sets the stamp", func(t *testing.T) {
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(false, true))
		col := k8seventsCollector()
		require.NoError(t, cvw.Default(createCtx(user), &col))
		assert.Equal(t, expectedStamp(t, &col), col.Annotations[rbac.AuthorizedRulesAnnotation])
	})

	t.Run("unauthorized user on create gets no stamp", func(t *testing.T) {
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(false, false))
		col := k8seventsCollector()
		require.NoError(t, cvw.Default(createCtx(user), &col))
		assert.NotContains(t, col.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("a user who holds the rules only in the collector namespace gets no stamp", func(t *testing.T) {
		// The collector requires cluster-wide rules, so a namespace admin must not obtain a stamp.
		c := fake.NewClientset()
		c.PrependReactor("create", "subjectaccessreviews", func(action kubeTesting.Action) (bool, runtime.Object, error) {
			sar := action.(kubeTesting.CreateAction).GetObject().DeepCopyObject().(*authv1.SubjectAccessReview)
			ra := sar.Spec.ResourceAttributes
			allowed := ra != nil && ra.Namespace != ""
			sar.Status = authv1.SubjectAccessReviewStatus{Allowed: allowed, Denied: !allowed}
			return true, sar, nil
		})
		cvw := newWebhook(rbacConfig(autoRBAC.Available), rbac.NewReviewer(c))
		col := k8seventsCollector()
		require.NoError(t, cvw.Default(createCtx(user), &col))
		assert.NotContains(t, col.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("a stamp set by a user who cannot grant all rules is removed", func(t *testing.T) {
		// The ServiceAccount holds the rules, so the existing escalation check passes, but the
		// user does not.
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(true, false))
		col := k8seventsCollector()
		col.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &col)}
		require.NoError(t, cvw.Default(createCtx(user), &col))
		assert.NotContains(t, col.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("an unkeyed stamp is removed on an update that changes nothing", func(t *testing.T) {
		// A value computed from the configuration alone, set before the operator checked stamps.
		col := k8seventsCollector()
		forged := sha256.Sum256([]byte(col.Namespace + naming.ServiceAccount(col.Name)))
		col.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: hex.EncodeToString(forged[:])}
		updated := *col.DeepCopy()
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(false, false))
		require.NoError(t, cvw.Default(updateCtx(t, authenticationv1.UserInfo{Username: "system:serviceaccount:kube-system:generic-garbage-collector"}, col), &updated))
		assert.NotContains(t, updated.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("feature disabled removes a stamp set on create", func(t *testing.T) {
		cvw := newWebhook(rbacConfig(autoRBAC.NotAvailable), getReviewerDelta(true, true))
		col := k8seventsCollector()
		col.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: "forged"}
		require.NoError(t, cvw.Default(createCtx(user), &col))
		assert.NotContains(t, col.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("feature disabled keeps an unchanged stamp on an operator update", func(t *testing.T) {
		// The operator removes its finalizer when automatic RBAC becomes unavailable; the stamp
		// must survive so that the collector keeps its grant once the feature is enabled again.
		old := k8seventsCollector()
		old.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &old)}
		old.Finalizers = []string{"opentelemetrycollector.opentelemetry.io/finalizer"}
		updated := *old.DeepCopy()
		updated.Finalizers = nil
		cvw := newWebhook(rbacConfig(autoRBAC.NotAvailable), getReviewerDelta(false, false))
		require.NoError(t, cvw.Default(updateCtx(t, authenticationv1.UserInfo{Username: operatorUsername}, old), &updated))
		assert.Equal(t, old.Annotations[rbac.AuthorizedRulesAnnotation], updated.Annotations[rbac.AuthorizedRulesAnnotation])
	})

	t.Run("feature disabled keeps an unchanged stamp when a user changes the rules", func(t *testing.T) {
		// Reconciliation rejects the stamp once the feature is enabled again, because it covers
		// the previous rules.
		old := k8seventsCollector()
		old.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &old)}
		updated := *old.DeepCopy()
		updated.Spec.Config.Receivers.Object["k8s_cluster"] = map[string]any{}
		updated.Spec.Config.Service.Pipelines["logs"].Receivers = append(updated.Spec.Config.Service.Pipelines["logs"].Receivers, "k8s_cluster")
		cvw := newWebhook(rbacConfig(autoRBAC.NotAvailable), getReviewerDelta(false, false))
		require.NoError(t, cvw.Default(updateCtx(t, user, old), &updated))
		assert.Equal(t, old.Annotations[rbac.AuthorizedRulesAnnotation], updated.Annotations[rbac.AuthorizedRulesAnnotation])
		assert.NotEqual(t, expectedStamp(t, &updated), updated.Annotations[rbac.AuthorizedRulesAnnotation])
	})

	t.Run("feature disabled removes a changed stamp", func(t *testing.T) {
		old := k8seventsCollector()
		old.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &old)}
		updated := *old.DeepCopy()
		updated.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: "update"}
		cvw := newWebhook(rbacConfig(autoRBAC.NotAvailable), getReviewerDelta(true, true))
		require.NoError(t, cvw.Default(updateCtx(t, user, old), &updated))
		assert.NotContains(t, updated.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("feature disabled does not parse the RBAC rules", func(t *testing.T) {
		cvw := newWebhook(rbacConfig(autoRBAC.NotAvailable), getReviewerDelta(true, true))
		col := k8seventsCollector()
		col.Spec.Config.Receivers.Object["kubeletstats"] = map[string]any{"auth_type": map[string]any{"invalid": true}}
		col.Spec.Config.Service.Pipelines["logs"].Receivers = append(col.Spec.Config.Service.Pipelines["logs"].Receivers, "kubeletstats")
		_, err := otelconfig.GetAllRbacRules(&col.Spec.Config, logr.Discard())
		require.Error(t, err)
		require.NoError(t, cvw.Default(createCtx(user), &col))
	})

	t.Run("without an authorization key no stamp is set", func(t *testing.T) {
		cvw := webhook.NewCollectorWebhook(logr.Discard(), testScheme, rbacConfig(autoRBAC.Available), getReviewerDelta(false, true), nil, nil, nil, nil)
		col := k8seventsCollector()
		require.NoError(t, cvw.Default(createCtx(user), &col))
		assert.NotContains(t, col.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("operator create sets the stamp when the operator holds the rules", func(t *testing.T) {
		// The fake reviewer answers ServiceAccount users with its first argument.
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(true, false))
		col := k8seventsCollector()
		require.NoError(t, cvw.Default(createCtx(authenticationv1.UserInfo{Username: operatorUsername}), &col))
		assert.Equal(t, expectedStamp(t, &col), col.Annotations[rbac.AuthorizedRulesAnnotation])
	})

	t.Run("operator update does not stamp a collector that had no stamp", func(t *testing.T) {
		old := k8seventsCollector()
		old.Spec.Config = v1beta1.Config{}
		updated := k8seventsCollector()
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(true, false))
		require.NoError(t, cvw.Default(updateCtx(t, authenticationv1.UserInfo{Username: operatorUsername}, old), &updated))
		assert.NotContains(t, updated.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("operator update renews the stamp of a collector with a valid stamp", func(t *testing.T) {
		old := k8seventsCollector()
		old.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &old)}
		updated := *old.DeepCopy()
		delete(updated.Annotations, rbac.AuthorizedRulesAnnotation)
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(true, false))
		require.NoError(t, cvw.Default(updateCtx(t, authenticationv1.UserInfo{Username: operatorUsername}, old), &updated))
		assert.Equal(t, old.Annotations[rbac.AuthorizedRulesAnnotation], updated.Annotations[rbac.AuthorizedRulesAnnotation])
	})

	t.Run("an update that changes nothing keeps a valid stamp without checking the user", func(t *testing.T) {
		old := k8seventsCollector()
		old.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &old)}
		updated := *old.DeepCopy()
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(false, false))
		require.NoError(t, cvw.Default(updateCtx(t, authenticationv1.UserInfo{Username: "system:serviceaccount:kube-system:generic-garbage-collector"}, old), &updated))
		assert.Equal(t, old.Annotations[rbac.AuthorizedRulesAnnotation], updated.Annotations[rbac.AuthorizedRulesAnnotation])
	})

	t.Run("a user who cannot grant the rules loses the stamp when changing them", func(t *testing.T) {
		old := k8seventsCollector()
		old.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &old)}
		updated := *old.DeepCopy()
		updated.Spec.ServiceAccount = "other-sa"
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(false, false))
		require.NoError(t, cvw.Default(updateCtx(t, user, old), &updated))
		assert.NotContains(t, updated.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("an update that only changes metadata never sets a stamp", func(t *testing.T) {
		// Controllers such as the garbage collector update collectors and may hold every rule.
		old := k8seventsCollector()
		updated := *old.DeepCopy()
		updated.OwnerReferences = nil
		updated.Labels = map[string]string{"changed": "true"}
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(true, true))
		require.NoError(t, cvw.Default(updateCtx(t, authenticationv1.UserInfo{Username: "system:serviceaccount:kube-system:generic-garbage-collector"}, old), &updated))
		assert.NotContains(t, updated.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("an authorized user stamps an existing collector by setting the annotation", func(t *testing.T) {
		// A collector created before the operator could create RBAC, or before stamps existed.
		old := k8seventsCollector()
		updated := *old.DeepCopy()
		updated.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: "update"}
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(false, true))
		require.NoError(t, cvw.Default(updateCtx(t, user, old), &updated))
		assert.Equal(t, expectedStamp(t, &updated), updated.Annotations[rbac.AuthorizedRulesAnnotation])
	})

	t.Run("a failed check fails the request", func(t *testing.T) {
		col := k8seventsCollector()
		cvw := newWebhook(rbacConfig(autoRBAC.Available), failingReviewer())
		require.Error(t, cvw.Default(createCtx(user), &col))
	})

	t.Run("an unavailable key keeps an unchanged stamp", func(t *testing.T) {
		old := k8seventsCollector()
		old.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &old)}
		updated := *old.DeepCopy()
		cvw := webhook.NewCollectorWebhook(logr.Discard(), testScheme, rbacConfig(autoRBAC.Available), getReviewerDelta(false, false), nil, nil, nil, nil).WithAuthorizationKey(failingKeySource{})
		require.NoError(t, cvw.Default(updateCtx(t, user, old), &updated))
		assert.Equal(t, old.Annotations[rbac.AuthorizedRulesAnnotation], updated.Annotations[rbac.AuthorizedRulesAnnotation])
	})

	t.Run("an unavailable key removes a stamp set on create", func(t *testing.T) {
		col := k8seventsCollector()
		col.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &col)}
		cvw := webhook.NewCollectorWebhook(logr.Discard(), testScheme, rbacConfig(autoRBAC.Available), getReviewerDelta(true, true), nil, nil, nil, nil).WithAuthorizationKey(failingKeySource{})
		require.NoError(t, cvw.Default(createCtx(user), &col))
		assert.NotContains(t, col.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("an operator update cannot add a stamp to a collector without a valid one", func(t *testing.T) {
		old := k8seventsCollector()
		updated := *old.DeepCopy()
		updated.Annotations = map[string]string{rbac.AuthorizedRulesAnnotation: expectedStamp(t, &updated)}
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(true, true))
		require.NoError(t, cvw.Default(updateCtx(t, authenticationv1.UserInfo{Username: operatorUsername}, old), &updated))
		assert.NotContains(t, updated.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	// Without the operator's ServiceAccount the webhook cannot tell the operator's own updates
	// apart, and the operator holds every rule it grants, so it sets no stamp at all.
	t.Run("without the operator's ServiceAccount a create gets no stamp", func(t *testing.T) {
		t.Setenv("SERVICE_ACCOUNT_NAME", "")
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(false, true))
		col := k8seventsCollector()
		require.NoError(t, cvw.Default(createCtx(user), &col))
		assert.NotContains(t, col.Annotations, rbac.AuthorizedRulesAnnotation)
	})

	t.Run("without the operator's ServiceAccount an operator update gets no stamp", func(t *testing.T) {
		t.Setenv("SERVICE_ACCOUNT_NAME", "")
		old := k8seventsCollector()
		old.Spec.Config = v1beta1.Config{}
		updated := k8seventsCollector()
		cvw := newWebhook(rbacConfig(autoRBAC.Available), getReviewerDelta(true, false))
		require.NoError(t, cvw.Default(updateCtx(t, authenticationv1.UserInfo{Username: operatorUsername}, old), &updated))
		assert.NotContains(t, updated.Annotations, rbac.AuthorizedRulesAnnotation)
	})
}
