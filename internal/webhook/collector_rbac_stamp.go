// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"context"
	"encoding/json"

	admissionv1 "k8s.io/api/admission/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	autoRBAC "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
	"github.com/open-telemetry/opentelemetry-operator/internal/otelconfig"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
)

// setAuthorizationStamp sets the authorization stamp (rbac.AuthorizedRulesAnnotation) on the
// collector when the requester may grant its ServiceAccount every RBAC rule the configuration
// requires, and removes a stamp that is not valid for the collector. Reconciliation grants rules
// the ServiceAccount does not hold only while the stamp is valid.
func (c CollectorWebhook) setAuthorizationStamp(ctx context.Context, otelcol *v1beta1.OpenTelemetryCollector) error {
	req, reqErr := admission.RequestFromContext(ctx)
	if reqErr != nil || c.reviewer == nil || !c.rbacFeatureEnabled() {
		delete(otelcol.Annotations, rbac.AuthorizedRulesAnnotation)
		return nil
	}
	clusterRules, namespacedRules, saName, err := c.requiredRBAC(otelcol)
	if err != nil {
		return err
	}
	if !rbac.HasRules(clusterRules, namespacedRules) {
		delete(otelcol.Annotations, rbac.AuthorizedRulesAnnotation)
		return nil
	}

	// Without a check of the requester, only a stamp that the update leaves unchanged is kept.
	current := otelcol.Annotations[rbac.AuthorizedRulesAnnotation]
	old, oldErr := oldCollector(req)
	unchanged := oldErr == nil && old != nil && old.Annotations[rbac.AuthorizedRulesAnnotation] == current
	key := c.authorizationKey(ctx)
	if key == nil {
		// Reconciliation verifies the stamp when the key is available again.
		if !unchanged {
			delete(otelcol.Annotations, rbac.AuthorizedRulesAnnotation)
		}
		return nil
	}

	expected := rbac.AuthorizedRulesHash(key, otelcol.Namespace, saName, clusterRules, namespacedRules)
	if !c.needsAuthorization(req, key, expected, current, old, oldErr) {
		if !unchanged || !rbac.AuthorizedRulesStampValid(key, current, otelcol.Namespace, saName, clusterRules, namespacedRules) {
			delete(otelcol.Annotations, rbac.AuthorizedRulesAnnotation)
		}
		return nil
	}
	allowed, err := c.userHoldsAllRules(ctx, req.UserInfo, clusterRules, namespacedRules, otelcol.Namespace, saName)
	if err != nil {
		return err
	}
	if !allowed {
		delete(otelcol.Annotations, rbac.AuthorizedRulesAnnotation)
		return nil
	}
	if otelcol.Annotations == nil {
		otelcol.Annotations = map[string]string{}
	}
	otelcol.Annotations[rbac.AuthorizedRulesAnnotation] = expected
	return nil
}

// needsAuthorization reports whether the requester must be checked before the stamp is set: on a
// create, or on an update that changes the required rules or the stamp. Other updates, such as
// finalizer, owner reference or label changes, which other controllers also make, never set a
// stamp. The operator updates collectors itself, for example during a version upgrade, and holds
// the rules it grants, so its updates may only renew the stamp of a collector whose old stamp was
// valid.
func (c CollectorWebhook) needsAuthorization(req admission.Request, key []byte, expected, current string, old *v1beta1.OpenTelemetryCollector, oldErr error) bool {
	if req.Operation != admissionv1.Update {
		return true
	}
	isOperator := c.operatorUser != "" && req.UserInfo.Username == c.operatorUser
	if oldErr != nil || old == nil {
		return !isOperator
	}
	oldCluster, oldNamespaced, oldSA, err := c.requiredRBAC(old)
	if err != nil {
		return !isOperator
	}
	oldStamp := old.Annotations[rbac.AuthorizedRulesAnnotation]
	if rbac.AuthorizedRulesHash(key, old.Namespace, oldSA, oldCluster, oldNamespaced) == expected && oldStamp == current {
		return false
	}
	if isOperator {
		return rbac.AuthorizedRulesStampValid(key, oldStamp, old.Namespace, oldSA, oldCluster, oldNamespaced)
	}
	return true
}

// oldCollector decodes the collector before an update. It returns nil for other operations.
func oldCollector(req admission.Request) (*v1beta1.OpenTelemetryCollector, error) {
	if req.Operation != admissionv1.Update {
		return nil, nil
	}
	old := &v1beta1.OpenTelemetryCollector{}
	if err := json.Unmarshal(req.OldObject.Raw, old); err != nil {
		return nil, err
	}
	return old, nil
}

// authorizationKey returns the authorization key, or nil when it cannot be resolved.
func (c CollectorWebhook) authorizationKey(ctx context.Context) []byte {
	if c.authzKey == nil {
		return nil
	}
	key, err := c.authzKey.AuthorizationKey(ctx)
	if err != nil {
		c.logger.Error(err, "unable to resolve the RBAC authorization key, the collector is admitted without an authorization stamp")
		return nil
	}
	if len(key) < rbac.MinAuthorizationKeyLen {
		return nil
	}
	return key
}

// rbacFeatureEnabled reports whether the operator may create cluster or namespaced RBAC.
func (c CollectorWebhook) rbacFeatureEnabled() bool {
	return c.cfg.Internal.CreateClusterRBACPermissions == autoRBAC.Available ||
		c.cfg.Internal.CreateNamespacedRBACPermissions == autoRBAC.Available
}

// requiredRBAC returns the cluster and namespaced rules the collector configuration requires and
// the name of the ServiceAccount they are granted to.
func (c CollectorWebhook) requiredRBAC(r *v1beta1.OpenTelemetryCollector) (clusterRules []rbacv1.PolicyRule, namespacedRules map[string][]rbacv1.PolicyRule, saName string, err error) {
	if clusterRules, err = otelconfig.GetAllRbacRules(&r.Spec.Config, c.logger); err != nil {
		return nil, nil, "", err
	}
	if namespacedRules, err = otelconfig.GetAllNamespacedRbacRules(&r.Spec.Config, c.logger); err != nil {
		return nil, nil, "", err
	}
	saName = r.Spec.ServiceAccount
	if saName == "" {
		saName = naming.ServiceAccount(r.Name)
	}
	return clusterRules, namespacedRules, saName, nil
}

// userHoldsAllRules reports whether the user holds every required rule, including rules the
// ServiceAccount already holds, so that a stamp cannot be obtained for a grant the user could not
// make.
func (c CollectorWebhook) userHoldsAllRules(ctx context.Context, user authenticationv1.UserInfo, clusterRules []rbacv1.PolicyRule, namespacedRules map[string][]rbacv1.PolicyRule, collectorNamespace, saName string) (bool, error) {
	// The ServiceAccount reviews only provide the resource attributes, with their namespaces, that
	// are then checked for the user.
	sars, err := c.reviewer.CheckPolicyRules(ctx, saName, collectorNamespace, rulePointers(clusterRules)...)
	if err != nil {
		return false, err
	}
	for targetNamespace, rules := range namespacedRules {
		nsSARs, nsErr := c.reviewer.CheckPolicyRulesInNamespace(ctx, saName, collectorNamespace, targetNamespace, rulePointers(rules)...)
		if nsErr != nil {
			return false, nsErr
		}
		sars = append(sars, nsSARs...)
	}
	userSARs, err := c.reviewer.CheckSARsForUser(ctx, user, sars)
	if err != nil {
		return false, err
	}
	allowed, _ := rbac.AllSubjectAccessReviewsAllowed(userSARs)
	return allowed, nil
}

func rulePointers(rules []rbacv1.PolicyRule) []*rbacv1.PolicyRule {
	ptrs := make([]*rbacv1.PolicyRule, len(rules))
	for i := range rules {
		ptrs[i] = &rules[i]
	}
	return ptrs
}
