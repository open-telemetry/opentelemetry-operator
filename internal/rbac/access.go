// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"context"
	"errors"
	"fmt"

	authenticationv1 "k8s.io/api/authentication/v1"
	v1 "k8s.io/api/authorization/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

const (
	serviceAccountFmtStr = "system:serviceaccount:%s:%s"
)

type SAReviewer interface {
	CheckPolicyRules(ctx context.Context, serviceAccount, serviceAccountNamespace string, rules ...*rbacv1.PolicyRule) ([]*v1.SubjectAccessReview, error)
	CheckPolicyRulesInNamespace(ctx context.Context, serviceAccount, serviceAccountNamespace, targetNamespace string, rules ...*rbacv1.PolicyRule) ([]*v1.SubjectAccessReview, error)
	CanAccess(ctx context.Context, serviceAccount, serviceAccountNamespace string, res *v1.ResourceAttributes, nonResourceAttributes *v1.NonResourceAttributes) (*v1.SubjectAccessReview, error)
}

var _ SAReviewer = &Reviewer{}

type Reviewer struct {
	client kubernetes.Interface
}

func NewReviewer(c kubernetes.Interface) *Reviewer {
	return &Reviewer{
		client: c,
	}
}

// AllSubjectAccessReviewsAllowed checks if all of subjectAccessReviews are explicitly allowed. If false, the method
// returns the reviews that were denied.
func AllSubjectAccessReviewsAllowed(subjectAccessReviews []*v1.SubjectAccessReview) (bool, []*v1.SubjectAccessReview) {
	allowed := true
	var deniedReviews []*v1.SubjectAccessReview
	for _, review := range subjectAccessReviews {
		if review.Status.Denied || !review.Status.Allowed {
			allowed = false
			deniedReviews = append(deniedReviews, review)
		}
	}
	return allowed, deniedReviews
}

// CheckPolicyRules is a convenience function that lets the caller check access for a set of PolicyRules.
func (r *Reviewer) CheckPolicyRules(ctx context.Context, serviceAccount, serviceAccountNamespace string, rules ...*rbacv1.PolicyRule) ([]*v1.SubjectAccessReview, error) {
	return r.CheckPolicyRulesInNamespace(ctx, serviceAccount, serviceAccountNamespace, "", rules...)
}

// CheckPolicyRulesInNamespace checks access for PolicyRules scoped to a specific namespace.
// When targetNamespace is empty, it checks cluster-scoped access.
func (r *Reviewer) CheckPolicyRulesInNamespace(ctx context.Context, serviceAccount, serviceAccountNamespace, targetNamespace string, rules ...*rbacv1.PolicyRule) ([]*v1.SubjectAccessReview, error) {
	var subjectAccessReviews []*v1.SubjectAccessReview
	var errs []error
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		resourceAttributes := policyRuleToResourceAttributes(rule)
		nonResourceAttributes := policyRuleToNonResourceAttributes(rule)
		for _, res := range resourceAttributes {
			if targetNamespace != "" {
				res.Namespace = targetNamespace
			}
			sar, err := r.CanAccess(ctx, serviceAccount, serviceAccountNamespace, res, nil)
			subjectAccessReviews = append(subjectAccessReviews, sar)
			errs = append(errs, err)
		}
		for _, nonResourceAttribute := range nonResourceAttributes {
			sar, err := r.CanAccess(ctx, serviceAccount, serviceAccountNamespace, nil, nonResourceAttribute)
			subjectAccessReviews = append(subjectAccessReviews, sar)
			errs = append(errs, err)
		}
	}
	return subjectAccessReviews, errors.Join(errs...)
}

// CanAccess checks if the given serviceAccount is able to access a single requested resource attribute.
// The operator uses this functionality to ensure that users have the right RBAC configured for collector
// related service accounts.
func (r *Reviewer) CanAccess(ctx context.Context, serviceAccount, serviceAccountNamespace string, res *v1.ResourceAttributes, nonResourceAttributes *v1.NonResourceAttributes) (*v1.SubjectAccessReview, error) {
	sar := &v1.SubjectAccessReview{
		Spec: v1.SubjectAccessReviewSpec{
			ResourceAttributes:    res,
			NonResourceAttributes: nonResourceAttributes,
			User:                  fmt.Sprintf(serviceAccountFmtStr, serviceAccountNamespace, serviceAccount),
		},
	}
	return r.client.AuthorizationV1().SubjectAccessReviews().Create(ctx, sar, metav1.CreateOptions{})
}

// CheckPolicyRulesForUser is a convenience function that checks whether a user holds all the
// permissions described by the given PolicyRules.
func (r *Reviewer) CheckPolicyRulesForUser(ctx context.Context, user authenticationv1.UserInfo, rules ...*rbacv1.PolicyRule) ([]*v1.SubjectAccessReview, error) {
	return r.CheckPolicyRulesForUserInNamespace(ctx, user, "", rules...)
}

// CheckPolicyRulesForUserInNamespace checks a user's access for PolicyRules scoped to a specific
// namespace. When targetNamespace is empty, it checks cluster-scoped access.
func (r *Reviewer) CheckPolicyRulesForUserInNamespace(ctx context.Context, user authenticationv1.UserInfo, targetNamespace string, rules ...*rbacv1.PolicyRule) ([]*v1.SubjectAccessReview, error) {
	var subjectAccessReviews []*v1.SubjectAccessReview
	var errs []error
	for _, rule := range rules {
		if rule == nil {
			continue
		}
		resourceAttributes := policyRuleToResourceAttributes(rule)
		nonResourceAttributes := policyRuleToNonResourceAttributes(rule)
		for _, res := range resourceAttributes {
			if targetNamespace != "" {
				res.Namespace = targetNamespace
			}
			sar, err := r.CanAccessAsUser(ctx, user, res, nil)
			subjectAccessReviews = append(subjectAccessReviews, sar)
			errs = append(errs, err)
		}
		for _, nonResourceAttribute := range nonResourceAttributes {
			sar, err := r.CanAccessAsUser(ctx, user, nil, nonResourceAttribute)
			subjectAccessReviews = append(subjectAccessReviews, sar)
			errs = append(errs, err)
		}
	}
	return subjectAccessReviews, errors.Join(errs...)
}

// CheckSARsForUser re-checks the resource attributes described by the given SubjectAccessReviews
// against a user identity. It is used to check whether a user holds the same permissions that
// a ServiceAccount was found to be missing: the caller runs CheckPolicyRules for the SA, collects
// the denied results, and passes them here to see whether the requesting user holds those
// permissions themselves.
func (r *Reviewer) CheckSARsForUser(ctx context.Context, user authenticationv1.UserInfo, sars []*v1.SubjectAccessReview) ([]*v1.SubjectAccessReview, error) {
	var result []*v1.SubjectAccessReview
	var errs []error
	for _, sar := range sars {
		userSAR, err := r.CanAccessAsUser(ctx, user, sar.Spec.ResourceAttributes, sar.Spec.NonResourceAttributes)
		result = append(result, userSAR)
		errs = append(errs, err)
	}
	return result, errors.Join(errs...)
}

// CanAccessAsUser checks whether a user is able to access a single requested resource attribute.
// The review carries the user's UID and extra fields, since some authorizers require them, e.g. AKS
// with Azure RBAC reads the "oid" extra field. See open-telemetry/opentelemetry-operator#5659.
func (r *Reviewer) CanAccessAsUser(ctx context.Context, user authenticationv1.UserInfo, res *v1.ResourceAttributes, nonResourceAttributes *v1.NonResourceAttributes) (*v1.SubjectAccessReview, error) {
	var extra map[string]v1.ExtraValue
	if len(user.Extra) > 0 {
		extra = make(map[string]v1.ExtraValue, len(user.Extra))
		for k, val := range user.Extra {
			extra[k] = v1.ExtraValue(val)
		}
	}
	sar := &v1.SubjectAccessReview{
		Spec: v1.SubjectAccessReviewSpec{
			ResourceAttributes:    res,
			NonResourceAttributes: nonResourceAttributes,
			User:                  user.Username,
			Groups:                user.Groups,
			UID:                   user.UID,
			Extra:                 extra,
		},
	}
	return r.client.AuthorizationV1().SubjectAccessReviews().Create(ctx, sar, metav1.CreateOptions{})
}

// policyRuleToResourceAttributes converts a single policy rule in to a list of resource attribute requests.
// policyRules have lists of resources, verbs, groups, etc. whereas resource attributes do not work on lists. This
// requires us to iterate over each list and flatten.
func policyRuleToResourceAttributes(rule *rbacv1.PolicyRule) []*v1.ResourceAttributes {
	var resourceAttributes []*v1.ResourceAttributes
	for _, verb := range rule.Verbs {
		for _, group := range rule.APIGroups {
			for _, resource := range rule.Resources {
				res := &v1.ResourceAttributes{
					Verb:     verb,
					Group:    group,
					Resource: resource,
				}
				resourceAttributes = append(resourceAttributes, res)
			}
		}
	}
	return resourceAttributes
}

// policyRuleToResourceAttributes converts a single policy rule in to a list of resource attribute requests.
// policyRules have lists of resources, verbs, groups, etc. whereas resource attributes do not work on lists. This
// requires us to iterate over each list and flatten.
func policyRuleToNonResourceAttributes(rule *rbacv1.PolicyRule) []*v1.NonResourceAttributes {
	var nonResourceAttributes []*v1.NonResourceAttributes
	for _, verb := range rule.Verbs {
		for _, nonResourceUrl := range rule.NonResourceURLs {
			nonResourceAttribute := &v1.NonResourceAttributes{
				Verb: verb,
				Path: nonResourceUrl,
			}
			nonResourceAttributes = append(nonResourceAttributes, nonResourceAttribute)
		}
	}
	return nonResourceAttributes
}
