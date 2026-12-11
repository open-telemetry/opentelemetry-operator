// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package rbac

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	rbacv1 "k8s.io/api/rbac/v1"
)

var (
	testAuthzKey  = bytes.Repeat([]byte{0x2a}, 32)
	testAuthzKey2 = bytes.Repeat([]byte{0x7f}, 32)
)

func TestAuthorizedRulesHashIsOrderIndependent(t *testing.T) {
	rulesA := []rbacv1.PolicyRule{
		{APIGroups: []string{""}, Resources: []string{"pods", "secrets"}, Verbs: []string{"get", "list"}},
		{APIGroups: []string{"apps"}, Resources: []string{"deployments"}, Verbs: []string{"watch"}},
	}
	// Same content, but every slice (and the rule list itself) reordered.
	rulesB := []rbacv1.PolicyRule{
		{APIGroups: []string{"apps"}, Resources: []string{"deployments"}, Verbs: []string{"watch"}},
		{APIGroups: []string{""}, Resources: []string{"secrets", "pods"}, Verbs: []string{"list", "get"}},
	}

	h1 := AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", rulesA, nil)
	h2 := AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", rulesB, nil)
	assert.NotEmpty(t, h1)
	assert.Equal(t, h1, h2, "hash must be independent of rule and field ordering")
}

func TestAuthorizedRulesHashBindsSubject(t *testing.T) {
	rules := []rbacv1.PolicyRule{
		{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get", "list"}},
	}
	base := AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", rules, nil)

	assert.NotEqual(t, base, AuthorizedRulesHash(testAuthzKey, "ns1", "sa2", rules, nil),
		"a different ServiceAccount must change the hash so a stamp cannot follow a swapped spec.serviceAccount")
	assert.NotEqual(t, base, AuthorizedRulesHash(testAuthzKey, "ns2", "sa1", rules, nil),
		"a different namespace must change the hash")
}

func TestAuthorizedRulesHashChangesWithRules(t *testing.T) {
	rules := []rbacv1.PolicyRule{
		{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get"}},
	}
	base := AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", rules, nil)

	more := append([]rbacv1.PolicyRule{}, rules...)
	more = append(more, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"configmaps"}, Verbs: []string{"get"}})
	assert.NotEqual(t, base, AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", more, nil), "adding a rule must change the hash")

	wider := []rbacv1.PolicyRule{
		{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get", "list"}},
	}
	assert.NotEqual(t, base, AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", wider, nil), "adding a verb must change the hash")
}

func TestAuthorizedRulesHashBindsNamespacedRuleNamespace(t *testing.T) {
	rule := []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get"}}}
	nsA := map[string][]rbacv1.PolicyRule{"team-a": rule}
	nsB := map[string][]rbacv1.PolicyRule{"team-b": rule}

	assert.NotEqual(t, AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", nil, nsA), AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", nil, nsB),
		"the target namespace of a namespaced rule must be part of the hash")
}

func TestAuthorizedRulesHashIsKeyed(t *testing.T) {
	rules := []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get"}}}
	h1 := AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", rules, nil)
	h2 := AuthorizedRulesHash(testAuthzKey2, "ns1", "sa1", rules, nil)
	assert.NotEmpty(t, h1)
	assert.NotEmpty(t, h2)
	assert.NotEqual(t, h1, h2, "the same rules under a different key must produce a different stamp")
}

func TestAuthorizedRulesHashRequiresAKey(t *testing.T) {
	rules := []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get"}}}
	assert.Empty(t, AuthorizedRulesHash(nil, "ns1", "sa1", rules, nil), "a nil key must not produce a stamp")
	assert.Empty(t, AuthorizedRulesHash([]byte{}, "ns1", "sa1", rules, nil), "an empty key must not produce a stamp")
	assert.Empty(t, AuthorizedRulesHash(bytes.Repeat([]byte{1}, 31), "ns1", "sa1", rules, nil), "a key shorter than 32 bytes must not produce a stamp")
}

func TestAuthorizedRulesStampValidMatchesAKeyedStamp(t *testing.T) {
	rules := []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get"}}}
	stamp := AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", rules, nil)
	assert.True(t, AuthorizedRulesStampValid(testAuthzKey, stamp, "ns1", "sa1", rules, nil))
}

func TestAuthorizedRulesStampValidRejectsWrongKey(t *testing.T) {
	rules := []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get"}}}
	stamp := AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", rules, nil)
	assert.False(t, AuthorizedRulesStampValid(testAuthzKey2, stamp, "ns1", "sa1", rules, nil),
		"a stamp minted under one key must not validate under another")
}

func TestAuthorizedRulesStampValidRejectsEmptyKeyOrStamp(t *testing.T) {
	rules := []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get"}}}
	stamp := AuthorizedRulesHash(testAuthzKey, "ns1", "sa1", rules, nil)
	assert.False(t, AuthorizedRulesStampValid(nil, stamp, "ns1", "sa1", rules, nil), "no key means no valid stamp")
	assert.False(t, AuthorizedRulesStampValid(testAuthzKey, "", "ns1", "sa1", rules, nil), "an empty stamp is never valid")
}

// TestAuthorizedRulesStampValidRejectsUnkeyedHash checks that a hash computed without the key, from
// inputs anyone can derive from the collector configuration, is not a valid stamp.
func TestAuthorizedRulesStampValidRejectsUnkeyedHash(t *testing.T) {
	rules := []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"get", "list"}}}
	forged := sha256.Sum256(canonicalRulesPayload("tenant-ns", "tenant-sa", rules, nil))
	assert.False(t, AuthorizedRulesStampValid(testAuthzKey, hex.EncodeToString(forged[:]), "tenant-ns", "tenant-sa", rules, nil),
		"an unkeyed sha256 of the public rules must not validate as an authorization stamp")
}
