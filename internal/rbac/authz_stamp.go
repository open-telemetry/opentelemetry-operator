// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"

	rbacv1 "k8s.io/api/rbac/v1"
)

// AuthorizedRulesAnnotation holds the authorization stamp of a collector: the AuthorizedRulesHash
// of the RBAC rules its configuration requires. The collector webhook sets it only for a requester
// allowed to grant all of these rules, and reconciliation grants rules the collector's
// ServiceAccount does not hold only while the stamp is valid. The value is keyed by a secret only
// the operator can read, because its inputs can be derived from the collector configuration.
const AuthorizedRulesAnnotation = "opentelemetry.io/rbac-authorized"

// MinAuthorizationKeyLen is the minimum length of the authorization key. A shorter key produces no
// stamp and validates none.
const MinAuthorizationKeyLen = 32

// AuthorizedRulesHash returns an HMAC-SHA256 over the ServiceAccount (namespace and name) and the
// cluster and per-namespace rules granted to it, independent of rule and field order. It returns
// the empty string when key is shorter than MinAuthorizationKeyLen.
func AuthorizedRulesHash(key []byte, namespace, serviceAccount string, clusterRules []rbacv1.PolicyRule, namespacedRules map[string][]rbacv1.PolicyRule) string {
	if len(key) < MinAuthorizationKeyLen {
		return ""
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(canonicalRulesPayload(namespace, serviceAccount, clusterRules, namespacedRules))
	return hex.EncodeToString(mac.Sum(nil))
}

// AuthorizedRulesStampValid reports whether stamp is the AuthorizedRulesHash of the given
// ServiceAccount and rules under key. It is false for an empty stamp or a too short key.
func AuthorizedRulesStampValid(key []byte, stamp, namespace, serviceAccount string, clusterRules []rbacv1.PolicyRule, namespacedRules map[string][]rbacv1.PolicyRule) bool {
	expected := AuthorizedRulesHash(key, namespace, serviceAccount, clusterRules, namespacedRules)
	if expected == "" || stamp == "" {
		return false
	}
	return hmac.Equal([]byte(stamp), []byte(expected))
}

// HasRules reports whether any cluster or namespaced rule is present.
func HasRules(clusterRules []rbacv1.PolicyRule, namespacedRules map[string][]rbacv1.PolicyRule) bool {
	if len(clusterRules) > 0 {
		return true
	}
	for _, rules := range namespacedRules {
		if len(rules) > 0 {
			return true
		}
	}
	return false
}

// canonicalRulesPayload returns the serialized ServiceAccount and rules that the stamp is computed
// over.
func canonicalRulesPayload(namespace, serviceAccount string, clusterRules []rbacv1.PolicyRule, namespacedRules map[string][]rbacv1.PolicyRule) []byte {
	// json.Marshal sorts map keys, so only the rule slices need sorting.
	canonNamespaced := make(map[string][]rbacv1.PolicyRule, len(namespacedRules))
	for ns, rules := range namespacedRules {
		if canon := canonicalizeRules(rules); len(canon) > 0 {
			canonNamespaced[ns] = canon
		}
	}

	payload := struct {
		Namespace       string                         `json:"namespace"`
		ServiceAccount  string                         `json:"serviceAccount"`
		ClusterRules    []rbacv1.PolicyRule            `json:"clusterRules,omitempty"`
		NamespacedRules map[string][]rbacv1.PolicyRule `json:"namespacedRules,omitempty"`
	}{
		Namespace:      namespace,
		ServiceAccount: serviceAccount,
		ClusterRules:   canonicalizeRules(clusterRules),
	}
	if len(canonNamespaced) > 0 {
		payload.NamespacedRules = canonNamespaced
	}

	// json.Marshal of this fixed struct cannot fail.
	b, _ := json.Marshal(payload)
	return b
}

// canonicalizeRules returns the rules with every string slice sorted and the rules sorted by their
// serialized form.
func canonicalizeRules(rules []rbacv1.PolicyRule) []rbacv1.PolicyRule {
	if len(rules) == 0 {
		return nil
	}
	out := make([]rbacv1.PolicyRule, 0, len(rules))
	for _, r := range rules {
		out = append(out, rbacv1.PolicyRule{
			APIGroups:       sortedCopy(r.APIGroups),
			Resources:       sortedCopy(r.Resources),
			ResourceNames:   sortedCopy(r.ResourceNames),
			Verbs:           sortedCopy(r.Verbs),
			NonResourceURLs: sortedCopy(r.NonResourceURLs),
		})
	}
	slices.SortFunc(out, func(a, b rbacv1.PolicyRule) int {
		ja, _ := json.Marshal(a)
		jb, _ := json.Marshal(b)
		return strings.Compare(string(ja), string(jb))
	})
	return out
}

func sortedCopy(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	slices.Sort(out)
	return out
}
