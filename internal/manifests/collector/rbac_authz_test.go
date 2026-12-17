// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package collector

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	autoRbac "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/otelconfig"
	irbac "github.com/open-telemetry/opentelemetry-operator/internal/rbac"
)

var authzTestKey = bytes.Repeat([]byte{0x5c}, irbac.MinAuthorizationKeyLen)

type staticAuthzKeySource struct{ key []byte }

func (s staticAuthzKeySource) AuthorizationKey(context.Context) ([]byte, error) { return s.key, nil }

// errAuthzKeySource fails to resolve the authorization key.
type errAuthzKeySource struct{}

func (errAuthzKeySource) AuthorizationKey(context.Context) ([]byte, error) {
	return nil, errors.New("key Secret unavailable")
}

// countingKeySource counts the lookups of the authorization key.
type countingKeySource struct{ calls int }

func (c *countingKeySource) AuthorizationKey(context.Context) ([]byte, error) {
	c.calls++
	return authzTestKey, nil
}

// noReviewsReviewer fails the test when automatic RBAC sends a SubjectAccessReview: every method
// of the embedded nil interface panics.
type noReviewsReviewer struct{ irbac.SAReviewer }

// liveClient returns a client whose cluster holds objs, as RBAC the operator created earlier.
func liveClient(objs ...client.Object) client.Client {
	return fake.NewClientBuilder().WithScheme(scheme.Scheme).WithObjects(objs...).Build()
}

// failingClient returns a client whose reads fail.
func failingClient(err error) client.Client {
	return fake.NewClientBuilder().WithScheme(scheme.Scheme).WithInterceptorFuncs(interceptor.Funcs{
		Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
			return err
		},
	}).Build()
}

func clusterRoleFrom(objs []client.Object) *rbacv1.ClusterRole {
	for _, o := range objs {
		if cr, ok := o.(*rbacv1.ClusterRole); ok {
			return cr
		}
	}
	return nil
}

func hasClusterRoleBinding(objs []client.Object) bool {
	for _, o := range objs {
		if _, ok := o.(*rbacv1.ClusterRoleBinding); ok {
			return true
		}
	}
	return false
}

// receivedEvents returns the events recorded so far.
func receivedEvents(recorder *events.FakeRecorder) []string {
	var out []string
	for {
		select {
		case e := <-recorder.Events:
			out = append(out, e)
		default:
			return out
		}
	}
}

func TestAuthorizeRBACManifests(t *testing.T) {
	// A config that requires a single cluster-scoped rule (nodes get/list).
	base, err := newParams("", "testdata/rbac_resourcedetectionprocessor_k8s.yaml", nil)
	require.NoError(t, err)
	base.Config.Internal.CreateClusterRBACPermissions = autoRbac.Available
	base.Reviewer = noReviewsReviewer{}
	keys := staticAuthzKeySource{key: authzTestKey}

	clusterRules, err := otelconfig.GetAllRbacRules(&base.OtelCol.Spec.Config, base.Log)
	require.NoError(t, err)
	require.NotEmpty(t, clusterRules, "test config must require cluster RBAC")
	nsRules, err := otelconfig.GetAllNamespacedRbacRules(&base.OtelCol.Spec.Config, base.Log)
	require.NoError(t, err)
	validStamp := irbac.AuthorizedRulesHash(authzTestKey, base.OtelCol.Namespace, ServiceAccountName(base.OtelCol), clusterRules, nsRules)

	buildObjs := func(p manifests.Params) []client.Object {
		cr, buildErr := ClusterRole(p)
		require.NoError(t, buildErr)
		crb, buildErr := ClusterRoleBinding(p)
		require.NoError(t, buildErr)
		return []client.Object{cr, crb}
	}
	// granted returns the ClusterRole and ClusterRoleBinding that an earlier reconcile of p
	// created, with the given rules.
	granted := func(p manifests.Params, rules []rbacv1.PolicyRule) []client.Object {
		objs := buildObjs(p)
		objs[0].(*rbacv1.ClusterRole).Rules = rules
		return objs
	}
	unstamped := func(c client.Client) manifests.Params {
		p := base
		p.OtelCol.Annotations = nil
		p.Client = c
		return p
	}

	t.Run("valid stamp grants the full rule set without reading the cluster", func(t *testing.T) {
		p := base
		p.OtelCol.Annotations = map[string]string{irbac.AuthorizedRulesAnnotation: validStamp}
		p.Client = failingClient(errors.New("the cluster must not be read"))

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		cr := clusterRoleFrom(out)
		require.NotNil(t, cr, "ClusterRole must be kept with a valid stamp")
		assert.Len(t, cr.Rules, len(clusterRules))
		assert.True(t, hasClusterRoleBinding(out))
	})

	t.Run("no stamp and nothing granted before drops the ClusterRole and its binding", func(t *testing.T) {
		p := unstamped(liveClient())

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		assert.Nil(t, clusterRoleFrom(out), "unauthorized ClusterRole must be dropped")
		assert.False(t, hasClusterRoleBinding(out), "a dropped ClusterRole must drop its binding")
	})

	t.Run("no stamp keeps the rules granted before, as after an upgrade", func(t *testing.T) {
		p := unstamped(nil)
		p.Client = liveClient(granted(p, clusterRules)...)

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		cr := clusterRoleFrom(out)
		require.NotNil(t, cr)
		assert.Equal(t, clusterRules, cr.Rules)
		assert.True(t, hasClusterRoleBinding(out))
	})

	t.Run("a changed ServiceAccount gets nothing that was granted to the old one", func(t *testing.T) {
		p := unstamped(nil)
		p.Client = liveClient(granted(p, clusterRules)...)
		p.OtelCol.Spec.ServiceAccount = "another-sa"

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		assert.Nil(t, clusterRoleFrom(out))
		assert.False(t, hasClusterRoleBinding(out))
	})

	t.Run("a deleted binding is not recreated", func(t *testing.T) {
		p := unstamped(nil)
		p.Client = liveClient(granted(p, clusterRules)[0])

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		assert.Nil(t, clusterRoleFrom(out))
		assert.False(t, hasClusterRoleBinding(out))
	})

	t.Run("a deleted role is not recreated", func(t *testing.T) {
		p := unstamped(nil)
		p.Client = liveClient(granted(p, clusterRules)[1])

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		assert.Nil(t, clusterRoleFrom(out))
		assert.False(t, hasClusterRoleBinding(out))
	})

	t.Run("a role of another collector grants nothing", func(t *testing.T) {
		p := unstamped(nil)
		live := granted(p, clusterRules)
		live[0].GetLabels()["app.kubernetes.io/instance"] = "default.other"
		p.Client = liveClient(live...)

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		assert.Nil(t, clusterRoleFrom(out))
		assert.False(t, hasClusterRoleBinding(out))
	})

	t.Run("a binding to another role grants nothing", func(t *testing.T) {
		p := unstamped(nil)
		live := granted(p, clusterRules)
		live[1].(*rbacv1.ClusterRoleBinding).RoleRef.Name = "cluster-admin"
		p.Client = liveClient(live...)

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		assert.Nil(t, clusterRoleFrom(out))
		assert.False(t, hasClusterRoleBinding(out))
	})

	t.Run("a partly granted rule keeps only the granted permissions", func(t *testing.T) {
		// A rule that grows, for example after an operator upgrade, must not remove the
		// permissions granted before.
		p := unstamped(nil)
		p.Client = liveClient(granted(p, []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"get", "list"}},
		})...)
		objs := buildObjs(p)
		objs[0].(*rbacv1.ClusterRole).Rules = []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"pods", "namespaces"}, Verbs: []string{"get", "list", "watch"}},
		}

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, objs)
		require.NoError(t, err)
		cr := clusterRoleFrom(out)
		require.NotNil(t, cr)
		assert.Equal(t, []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"get"}},
			{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"list"}},
		}, cr.Rules)
		assert.True(t, hasClusterRoleBinding(out))
	})

	t.Run("a wildcard rule granted before covers the required rules", func(t *testing.T) {
		p := unstamped(nil)
		p.Client = liveClient(granted(p, []rbacv1.PolicyRule{
			{APIGroups: []string{"*"}, Resources: []string{"*"}, Verbs: []string{"*"}},
		})...)

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		cr := clusterRoleFrom(out)
		require.NotNil(t, cr)
		assert.Equal(t, clusterRules, cr.Rules)
	})

	t.Run("a subresource wildcard granted before covers the subresource", func(t *testing.T) {
		p := unstamped(nil)
		p.Client = liveClient(granted(p, []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"*/status"}, Verbs: []string{"get"}},
		})...)
		objs := buildObjs(p)
		objs[0].(*rbacv1.ClusterRole).Rules = []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"pods/status", "pods"}, Verbs: []string{"get"}},
		}

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, objs)
		require.NoError(t, err)
		cr := clusterRoleFrom(out)
		require.NotNil(t, cr)
		assert.Equal(t, []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"pods/status"}, Verbs: []string{"get"}},
		}, cr.Rules)
	})

	t.Run("a rule granted for some resource names does not cover all names", func(t *testing.T) {
		p := unstamped(nil)
		p.Client = liveClient(granted(p, []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"nodes"}, ResourceNames: []string{"node-a"}, Verbs: []string{"get", "list"}},
		})...)

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		assert.Nil(t, clusterRoleFrom(out))
	})

	t.Run("a read error aborts rather than pruning", func(t *testing.T) {
		p := unstamped(failingClient(errors.New("boom")))

		_, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.Error(t, err, "a read error must abort reconcile, not be read as 'not granted'")
	})

	t.Run("a stamp made with another key is not valid", func(t *testing.T) {
		wrongKey := bytes.Repeat([]byte{0x11}, irbac.MinAuthorizationKeyLen)
		forged := irbac.AuthorizedRulesHash(wrongKey, base.OtelCol.Namespace, ServiceAccountName(base.OtelCol), clusterRules, nsRules)
		p := unstamped(liveClient())
		p.OtelCol.Annotations = map[string]string{irbac.AuthorizedRulesAnnotation: forged}

		out, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		assert.Nil(t, clusterRoleFrom(out), "a wrong-key stamp must not be honored")
		assert.False(t, hasClusterRoleBinding(out))
	})

	t.Run("an unresolvable key does not abort and keeps the rules granted before", func(t *testing.T) {
		p := unstamped(nil)
		p.Client = liveClient(granted(p, clusterRules)...)
		p.OtelCol.Annotations = map[string]string{irbac.AuthorizedRulesAnnotation: validStamp} // cannot be verified now

		out, err := AuthorizeRBACManifests(t.Context(), p, errAuthzKeySource{}, buildObjs(p))
		require.NoError(t, err, "a key-resolution error must not abort the reconcile")
		cr := clusterRoleFrom(out)
		require.NotNil(t, cr, "rules granted before must be kept even when the stamp cannot be verified")
		assert.Len(t, cr.Rules, len(clusterRules))
		assert.True(t, hasClusterRoleBinding(out))
	})

	t.Run("an unresolvable key grants nothing new", func(t *testing.T) {
		p := unstamped(liveClient())
		p.OtelCol.Annotations = map[string]string{irbac.AuthorizedRulesAnnotation: validStamp} // cannot be verified now

		out, err := AuthorizeRBACManifests(t.Context(), p, errAuthzKeySource{}, buildObjs(p))
		require.NoError(t, err, "a key-resolution error must not abort the reconcile")
		assert.Nil(t, clusterRoleFrom(out), "without a verifiable stamp nothing new is granted")
		assert.False(t, hasClusterRoleBinding(out))
	})

	t.Run("without a stamp the key is not looked up", func(t *testing.T) {
		p := unstamped(liveClient())
		counting := &countingKeySource{}

		_, err := AuthorizeRBACManifests(t.Context(), p, counting, buildObjs(p))
		require.NoError(t, err)
		assert.Zero(t, counting.calls)
	})

	t.Run("a Role left without rules is dropped with its binding only", func(t *testing.T) {
		nsParams, err := newParams("", "testdata/rbac_k8sattributes_filter_namespace.yaml", nil)
		require.NoError(t, err)
		nsParams.Config.Internal.CreateNamespacedRBACPermissions = autoRbac.Available
		nsParams.Reviewer = noReviewsReviewer{}
		nsParams.OtelCol.Annotations = nil
		roles, err := Roles(nsParams)
		require.NoError(t, err)
		require.Len(t, roles, 1)
		bindings, err := RoleBindings(nsParams)
		require.NoError(t, err)
		require.Len(t, bindings, 1)
		// The same Role and binding in a second namespace, which was never granted.
		otherRole, otherBinding := roles[0].DeepCopy(), bindings[0].DeepCopy()
		otherRole.Namespace, otherBinding.Namespace = "other", "other"
		nsParams.Client = liveClient(roles[0].DeepCopy(), bindings[0].DeepCopy())

		out, err := AuthorizeRBACManifests(t.Context(), nsParams, keys, []client.Object{roles[0], bindings[0], otherRole, otherBinding})
		require.NoError(t, err)
		var kept []string
		for _, o := range out {
			kept = append(kept, fmt.Sprintf("%T/%s", o, o.GetNamespace()))
		}
		ns := roles[0].Namespace
		assert.ElementsMatch(t, []string{"*v1.Role/" + ns, "*v1.RoleBinding/" + ns}, kept)
	})

	t.Run("withheld permissions are reported in a Warning event on the collector", func(t *testing.T) {
		recorder := events.NewFakeRecorder(10)
		p := unstamped(liveClient())
		p.Recorder = recorder

		_, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		got := receivedEvents(recorder)
		require.Len(t, got, 1)
		assert.True(t, strings.HasPrefix(got[0], "Warning RBACPermissionsWithheld "), got[0])
		assert.Contains(t, got[0], "get,list nodes")
		assert.Contains(t, got[0], "kubectl annotate opentelemetrycollector test -n default opentelemetry.io/rbac-authorized=update --overwrite")
	})

	t.Run("no event when nothing is withheld", func(t *testing.T) {
		recorder := events.NewFakeRecorder(10)
		p := unstamped(nil)
		p.Client = liveClient(granted(p, clusterRules)...)
		p.Recorder = recorder

		_, err := AuthorizeRBACManifests(t.Context(), p, keys, buildObjs(p))
		require.NoError(t, err)
		assert.Empty(t, receivedEvents(recorder))
	})
}

func TestWithheldNote(t *testing.T) {
	col := "my-collector"
	ns := "observability"

	t.Run("permissions are grouped by resource and sorted", func(t *testing.T) {
		note := withheldNote(col, ns, []withheldPermission{
			{namespace: "apps", rule: rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"watch"}}},
			{rule: rbacv1.PolicyRule{APIGroups: []string{"apps"}, Resources: []string{"replicasets"}, Verbs: []string{"list"}}},
			{rule: rbacv1.PolicyRule{APIGroups: []string{"apps"}, Resources: []string{"replicasets"}, Verbs: []string{"get"}}},
			{rule: rbacv1.PolicyRule{NonResourceURLs: []string{"/metrics"}, Verbs: []string{"get"}}},
			{namespace: "apps", rule: rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"list"}}},
		})
		assert.Contains(t, note, ": get /metrics; get,list replicasets.apps; list,watch pods in namespace apps. ")
	})

	t.Run("the note stays within the Event API limit", func(t *testing.T) {
		var many []withheldPermission
		for i := range 200 {
			many = append(many, withheldPermission{rule: rbacv1.PolicyRule{
				APIGroups: []string{"example.com"}, Resources: []string{fmt.Sprintf("resource%03d", i)}, Verbs: []string{"get"},
			}})
		}
		note := withheldNote(col, ns, many)
		assert.LessOrEqual(t, len(note), maxEventNoteLength)
		assert.Contains(t, note, "more")
		assert.Contains(t, note, "kubectl annotate opentelemetrycollector my-collector -n observability")
	})
}
