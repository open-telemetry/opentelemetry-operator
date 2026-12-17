// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package collector

import (
	"context"
	"fmt"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"

	autoRbac "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/manifestutils"
	"github.com/open-telemetry/opentelemetry-operator/internal/otelconfig"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
)

const (
	// reasonRBACPermissionsWithheld is the reason of the Warning event that lists the permissions
	// automatic RBAC did not grant.
	reasonRBACPermissionsWithheld = "RBACPermissionsWithheld"
	// maxEventNoteLength is the longest note the Event API accepts.
	maxEventNoteLength = 1024
)

// AuthorizeRBACManifests limits the ClusterRole and Roles that automatic RBAC grants to the
// collector's ServiceAccount. Reconciliation has no requesting user, so all required rules are
// granted only when the collector carries a valid authorization stamp, which the webhook sets for a
// requester allowed to grant them. Otherwise only the permissions that automatic RBAC granted the
// ServiceAccount before are kept, read from the roles and bindings the operator created for the
// collector, so no new permission is added and no existing one is removed. The permissions left out
// are reported in a Warning event on the collector.
//
// A role left without rules is dropped together with its binding. An error reading the existing
// roles aborts the reconcile, because reading it as "not granted" would remove permissions from the
// live role.
func AuthorizeRBACManifests(ctx context.Context, params manifests.Params, keySource rbac.AuthorizationKeySource, objs []client.Object) ([]client.Object, error) {
	if params.Config.Internal.CreateClusterRBACPermissions != autoRbac.Available &&
		params.Config.Internal.CreateNamespacedRBACPermissions != autoRbac.Available {
		return objs, nil
	}

	clusterRules, err := otelconfig.GetAllRbacRules(&params.OtelCol.Spec.Config, params.Log)
	if err != nil {
		return nil, err
	}
	namespacedRules, err := otelconfig.GetAllNamespacedRbacRules(&params.OtelCol.Spec.Config, params.Log)
	if err != nil {
		return nil, err
	}
	if !rbac.HasRules(clusterRules, namespacedRules) {
		return objs, nil
	}

	saName := ServiceAccountName(params.OtelCol)
	colNamespace := params.OtelCol.Namespace
	colName := fmt.Sprintf("%s/%s", colNamespace, params.OtelCol.Name)

	if stamp := params.OtelCol.Annotations[rbac.AuthorizedRulesAnnotation]; stamp != "" && keySource != nil {
		key, keyErr := keySource.AuthorizationKey(ctx)
		if keyErr != nil {
			// Without the key the stamp cannot be verified; keep what was granted before.
			params.Log.Error(keyErr, "unable to resolve the RBAC authorization key, keeping only RBAC granted before", "collector", colName)
		} else if rbac.AuthorizedRulesStampValid(key, stamp, colNamespace, saName, clusterRules, namespacedRules) {
			return objs, nil
		}
	}
	if params.Client == nil {
		return nil, fmt.Errorf("cannot authorize RBAC for collector %s: no client available", colName)
	}

	var withheld []withheldPermission
	// dropped records the namespaces of roles left without rules; "" stands for the ClusterRole.
	dropped := map[string]bool{}
	kept := make([]client.Object, 0, len(objs))
	for _, obj := range objs {
		var rules *[]rbacv1.PolicyRule
		switch o := obj.(type) {
		case *rbacv1.ClusterRole:
			rules = &o.Rules
		case *rbacv1.Role:
			rules = &o.Rules
		default:
			kept = append(kept, obj)
			continue
		}
		granted, grantErr := grantedRules(ctx, params, saName, obj, bindingOf(obj, objs))
		if grantErr != nil {
			return nil, fmt.Errorf("failed to read the RBAC granted to collector %s: %w", colName, grantErr)
		}
		var held []rbacv1.PolicyRule
		for _, rule := range *rules {
			ruleHeld, ruleWithheld := grantedPart(rule, granted)
			held = append(held, ruleHeld...)
			for _, w := range ruleWithheld {
				withheld = append(withheld, withheldPermission{namespace: obj.GetNamespace(), rule: w})
			}
		}
		*rules = held
		if len(held) == 0 {
			dropped[obj.GetNamespace()] = true
			continue
		}
		kept = append(kept, obj)
	}

	if len(withheld) > 0 {
		note := withheldNote(params.OtelCol.Name, colNamespace, withheld)
		params.Log.V(1).Info("automatic RBAC withheld permissions from a collector without a valid authorization annotation", "collector", colName, "note", note)
		if params.Recorder != nil {
			params.Recorder.Eventf(&params.OtelCol, nil, corev1.EventTypeWarning, reasonRBACPermissionsWithheld, reasonRBACPermissionsWithheld, "%s", note)
		}
	}
	if len(dropped) == 0 {
		return kept, nil
	}

	// The collector emits one ClusterRole and at most one Role per namespace, so a binding is
	// matched to its role by namespace.
	return slices.DeleteFunc(kept, func(obj client.Object) bool {
		switch o := obj.(type) {
		case *rbacv1.ClusterRoleBinding:
			return dropped[""]
		case *rbacv1.RoleBinding:
			return dropped[o.Namespace]
		}
		return false
	}), nil
}

// bindingOf returns the binding among objs that binds role, or nil.
func bindingOf(role client.Object, objs []client.Object) client.Object {
	for _, obj := range objs {
		switch b := obj.(type) {
		case *rbacv1.ClusterRoleBinding:
			if _, ok := role.(*rbacv1.ClusterRole); ok && b.RoleRef.Kind == "ClusterRole" && b.RoleRef.Name == role.GetName() {
				return b
			}
		case *rbacv1.RoleBinding:
			if _, ok := role.(*rbacv1.Role); ok && b.Namespace == role.GetNamespace() && b.RoleRef.Kind == "Role" && b.RoleRef.Name == role.GetName() {
				return b
			}
		}
	}
	return nil
}

// grantedRules returns the rules that automatic RBAC granted the collector's ServiceAccount before,
// read from the existing role and binding with the names of role and binding. A missing role or
// binding, one the operator did not create for this collector, or a binding that does not bind the
// role to saName grants nothing, so a new ServiceAccount gets nothing and a deleted role or binding
// is not recreated. The objects are read through the operator's client, which serves them from its
// cache.
func grantedRules(ctx context.Context, params manifests.Params, saName string, role, binding client.Object) ([]rbacv1.PolicyRule, error) {
	if binding == nil {
		return nil, nil
	}
	var (
		liveRole    client.Object
		liveBinding client.Object
	)
	switch role.(type) {
	case *rbacv1.ClusterRole:
		liveRole, liveBinding = &rbacv1.ClusterRole{}, &rbacv1.ClusterRoleBinding{}
	case *rbacv1.Role:
		liveRole, liveBinding = &rbacv1.Role{}, &rbacv1.RoleBinding{}
	default:
		return nil, nil
	}
	owner := labels.SelectorFromSet(manifestutils.SelectorLabels(params.OtelCol.ObjectMeta, ComponentOpenTelemetryCollector))
	for _, o := range []struct{ desired, live client.Object }{{role, liveRole}, {binding, liveBinding}} {
		if err := params.Client.Get(ctx, client.ObjectKeyFromObject(o.desired), o.live); err != nil {
			if apierrors.IsNotFound(err) {
				return nil, nil
			}
			return nil, err
		}
		if !owner.Matches(labels.Set(o.live.GetLabels())) {
			return nil, nil
		}
	}

	var (
		rules    []rbacv1.PolicyRule
		roleRef  rbacv1.RoleRef
		subjects []rbacv1.Subject
		roleKind string
	)
	switch r := liveRole.(type) {
	case *rbacv1.ClusterRole:
		rules, roleKind = r.Rules, "ClusterRole"
	case *rbacv1.Role:
		rules, roleKind = r.Rules, "Role"
	}
	switch b := liveBinding.(type) {
	case *rbacv1.ClusterRoleBinding:
		roleRef, subjects = b.RoleRef, b.Subjects
	case *rbacv1.RoleBinding:
		roleRef, subjects = b.RoleRef, b.Subjects
	}
	if roleRef.APIGroup != rbacv1.GroupName || roleRef.Kind != roleKind || roleRef.Name != role.GetName() {
		return nil, nil
	}
	boundToServiceAccount := slices.ContainsFunc(subjects, func(s rbacv1.Subject) bool {
		return s.Kind == rbacv1.ServiceAccountKind && s.APIGroup == "" && s.Name == saName && s.Namespace == params.OtelCol.Namespace
	})
	if !boundToServiceAccount {
		return nil, nil
	}
	return rules, nil
}

// grantedPart splits rule into the permissions that granted covers and the rest. A rule covered
// whole is returned unchanged; otherwise each covered permission becomes a rule of its own. A rule
// without permissions grants nothing and is dropped.
func grantedPart(rule rbacv1.PolicyRule, granted []rbacv1.PolicyRule) (held, withheld []rbacv1.PolicyRule) {
	for _, p := range permissions(rule) {
		if slices.ContainsFunc(granted, func(g rbacv1.PolicyRule) bool { return covers(g, p) }) {
			held = append(held, p)
		} else {
			withheld = append(withheld, p)
		}
	}
	if len(held) > 0 && len(withheld) == 0 {
		return []rbacv1.PolicyRule{rule}, nil
	}
	return held, withheld
}

// permissions splits rule into rules of a single permission: one verb on one resource of one API
// group, or on one non-resource URL, and one resource name when rule names some.
func permissions(rule rbacv1.PolicyRule) []rbacv1.PolicyRule {
	names := rule.ResourceNames
	if len(names) == 0 {
		names = []string{""}
	}
	var out []rbacv1.PolicyRule
	for _, verb := range rule.Verbs {
		for _, group := range rule.APIGroups {
			for _, resource := range rule.Resources {
				for _, name := range names {
					p := rbacv1.PolicyRule{APIGroups: []string{group}, Resources: []string{resource}, Verbs: []string{verb}}
					if name != "" {
						p.ResourceNames = []string{name}
					}
					out = append(out, p)
				}
			}
		}
		for _, url := range rule.NonResourceURLs {
			out = append(out, rbacv1.PolicyRule{NonResourceURLs: []string{url}, Verbs: []string{verb}})
		}
	}
	return out
}

// covers reports whether rule g allows permission p, a rule from permissions.
func covers(g, p rbacv1.PolicyRule) bool {
	if !matchesAny(g.Verbs, p.Verbs[0], rbacv1.VerbAll) {
		return false
	}
	if len(p.NonResourceURLs) > 0 {
		url := p.NonResourceURLs[0]
		return slices.ContainsFunc(g.NonResourceURLs, func(granted string) bool {
			prefix, wildcard := strings.CutSuffix(granted, "*")
			return granted == url || (wildcard && strings.HasPrefix(url, prefix))
		})
	}
	resource := p.Resources[0]
	// As in Kubernetes RBAC, "*/<subresource>" covers that subresource of every resource.
	_, subresource, isSubresource := strings.Cut(resource, "/")
	resourceCovered := matchesAny(g.Resources, resource, rbacv1.ResourceAll) ||
		(isSubresource && slices.Contains(g.Resources, "*/"+subresource))
	if !resourceCovered || !matchesAny(g.APIGroups, p.APIGroups[0], rbacv1.APIGroupAll) {
		return false
	}
	return len(g.ResourceNames) == 0 || (len(p.ResourceNames) > 0 && slices.Contains(g.ResourceNames, p.ResourceNames[0]))
}

func matchesAny(values []string, value, all string) bool {
	return slices.Contains(values, value) || slices.Contains(values, all)
}

// withheldPermission is a permission automatic RBAC did not grant, in namespace, or cluster-wide
// when namespace is empty.
type withheldPermission struct {
	namespace string
	rule      rbacv1.PolicyRule
}

// withheldNote describes the withheld permissions of collector name in namespace and how to grant
// them, in at most maxEventNoteLength bytes. Permissions on the same resource are listed together,
// sorted, so that the note is the same on every reconcile.
func withheldNote(name, namespace string, withheld []withheldPermission) string {
	verbs := map[string][]string{}
	for _, w := range withheld {
		var target string
		if len(w.rule.NonResourceURLs) > 0 {
			target = w.rule.NonResourceURLs[0]
		} else {
			target = w.rule.Resources[0]
			if group := w.rule.APIGroups[0]; group != "" {
				target += "." + group
			}
			if len(w.rule.ResourceNames) > 0 {
				target += "/" + w.rule.ResourceNames[0]
			}
		}
		if w.namespace != "" {
			target += " in namespace " + w.namespace
		}
		if !slices.Contains(verbs[target], w.rule.Verbs[0]) {
			verbs[target] = append(verbs[target], w.rule.Verbs[0])
		}
	}
	entries := make([]string, 0, len(verbs))
	for target, v := range verbs {
		slices.Sort(v)
		entries = append(entries, strings.Join(v, ",")+" "+target)
	}
	slices.Sort(entries)

	head := fmt.Sprintf("The collector has no valid %s annotation, so automatic RBAC did not grant these permissions that its configuration requires: ", rbac.AuthorizedRulesAnnotation)
	tail := fmt.Sprintf(". A user who holds them can grant them with: kubectl annotate opentelemetrycollector %s -n %s %s=update --overwrite", name, namespace, rbac.AuthorizedRulesAnnotation)
	list := strings.Join(entries, "; ")
	for shown := len(entries) - 1; len(head)+len(list)+len(tail) > maxEventNoteLength && shown >= 0; shown-- {
		list = strings.Join(append(entries[:shown:shown], fmt.Sprintf("and %d more", len(entries)-shown)), "; ")
	}
	return head + list + tail
}
