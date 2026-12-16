// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package vap

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestBuildPolicy(t *testing.T) {
	policy := buildPolicy()

	assert.Equal(t, policyName, policy.Name)
	assert.Equal(t, managedBy, policy.Labels["app.kubernetes.io/managed-by"])

	require.NotNil(t, policy.Spec.FailurePolicy)
	assert.Equal(t, admissionregistrationv1.Fail, *policy.Spec.FailurePolicy)

	// Match conditions: should have one condition checking for inject annotations.
	require.Len(t, policy.Spec.MatchConditions, 1)
	assert.Equal(t, "has-otel-inject-annotation", policy.Spec.MatchConditions[0].Name)
	assert.Contains(t, policy.Spec.MatchConditions[0].Expression, "sidecar.opentelemetry.io/inject")
	assert.Contains(t, policy.Spec.MatchConditions[0].Expression, "instrumentation.opentelemetry.io/inject-")

	// Match constraints: should match pod CREATE operations.
	require.NotNil(t, policy.Spec.MatchConstraints)
	require.Len(t, policy.Spec.MatchConstraints.ResourceRules, 1)
	rule := policy.Spec.MatchConstraints.ResourceRules[0]
	assert.Equal(t, []admissionregistrationv1.OperationType{admissionregistrationv1.Create}, rule.Operations)
	assert.Equal(t, []string{""}, rule.Rule.APIGroups)
	assert.Equal(t, []string{"v1"}, rule.Rule.APIVersions)
	assert.Equal(t, []string{"pods"}, rule.Rule.Resources)

	// Variables: sa and crossNamespaceRefs.
	require.Len(t, policy.Spec.Variables, 2)
	assert.Equal(t, "sa", policy.Spec.Variables[0].Name)
	assert.Equal(t, "crossNamespaceRefs", policy.Spec.Variables[1].Name)
	assert.Contains(t, policy.Spec.Variables[1].Expression, "request.namespace")

	// Validations: one validation using authorizer.serviceAccount.
	require.Len(t, policy.Spec.Validations, 1)
	assert.Contains(t, policy.Spec.Validations[0].Expression, "authorizer.serviceAccount")
	assert.Contains(t, policy.Spec.Validations[0].Expression, "opentelemetrycollectors")
	assert.Contains(t, policy.Spec.Validations[0].Expression, "instrumentations")
	require.NotNil(t, policy.Spec.Validations[0].Reason)
	assert.Equal(t, metav1.StatusReasonForbidden, *policy.Spec.Validations[0].Reason)
}

func TestBuildBinding(t *testing.T) {
	binding := buildBinding()

	assert.Equal(t, policyName, binding.Name)
	assert.Equal(t, managedBy, binding.Labels["app.kubernetes.io/managed-by"])
	assert.Equal(t, policyName, binding.Spec.PolicyName)
	assert.Equal(t, []admissionregistrationv1.ValidationAction{admissionregistrationv1.Deny}, binding.Spec.ValidationActions)
}

func TestBuildPolicyMatchesKCSName(t *testing.T) {
	policy := buildPolicy()
	binding := buildBinding()

	assert.Equal(t, "otel-cross-namespace-injection", policy.Name)
	assert.Equal(t, "otel-cross-namespace-injection", binding.Name)
	assert.Equal(t, policy.Name, binding.Spec.PolicyName)
}
