// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package podmutation_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	. "github.com/open-telemetry/opentelemetry-operator/internal/webhook/podmutation"
)

const (
	requestsMetric = "opentelemetry_operator_pod_mutation_requests_total"
	errorsMetric   = "opentelemetry_operator_pod_mutation_errors_total"
)

type stubMutator struct {
	name string
	err  error
}

func (s stubMutator) Name() string { return s.name }

func (s stubMutator) Mutate(_ context.Context, _ corev1.Namespace, pod corev1.Pod) (corev1.Pod, error) {
	return pod, s.err
}

// counterValue returns the value of the counter series with the given labels, or zero if it does not exist yet.
func counterValue(t *testing.T, name string, labels map[string]string) float64 {
	t.Helper()
	families, err := metrics.Registry.Gather()
	require.NoError(t, err)
	for _, family := range families {
		if family.GetName() != name {
			continue
		}
		for _, m := range family.GetMetric() {
			got := map[string]string{}
			for _, l := range m.GetLabel() {
				got[l.GetName()] = l.GetValue()
			}
			if assert.ObjectsAreEqual(labels, got) {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

func TestPodMutationMetrics(t *testing.T) {
	ns := corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "pod-mutation-metrics"}}
	require.NoError(t, k8sClient.Create(context.Background(), &ns))
	t.Cleanup(func() { _ = k8sClient.Delete(context.Background(), &ns) })

	encoded, err := json.Marshal(corev1.Pod{})
	require.NoError(t, err)
	validReq := admission.Request{AdmissionRequest: admv1.AdmissionRequest{
		Namespace: ns.Name,
		Object:    runtime.RawExtension{Raw: encoded},
	}}
	missingNamespaceReq := admission.Request{AdmissionRequest: admv1.AdmissionRequest{
		Namespace: "pod-mutation-metrics-missing",
		Object:    runtime.RawExtension{Raw: encoded},
	}}

	for _, tt := range []struct {
		name     string
		req      admission.Request
		mutators []PodMutator
		// errorLabels is the error series expected to increase by one, or nil if the request succeeds.
		errorLabels map[string]string
	}{
		{
			name:     "successful request",
			req:      validReq,
			mutators: []PodMutator{stubMutator{name: "stub"}},
		},
		{
			name:        "request that cannot be decoded",
			req:         admission.Request{},
			errorLabels: map[string]string{"stage": "decode", "mutator": ""},
		},
		{
			name:        "namespace does not exist",
			req:         missingNamespaceReq,
			errorLabels: map[string]string{"stage": "namespace_lookup", "mutator": ""},
		},
		{
			name: "mutator fails",
			req:  validReq,
			mutators: []PodMutator{
				stubMutator{name: "first"},
				stubMutator{name: "second", err: errors.New("mutation failed")},
			},
			errorLabels: map[string]string{"stage": "mutate", "mutator": "second"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewWebhookHandler(config.New(), logger, admission.NewDecoder(scheme.Scheme), k8sClient, tt.mutators)

			requestsBefore := counterValue(t, requestsMetric, map[string]string{})
			errorsBefore := map[string]float64{}
			for _, stage := range []string{"decode", "namespace_lookup", "mutate", "marshal"} {
				for _, mutator := range []string{"", "first", "second", "stub"} {
					labels := map[string]string{"stage": stage, "mutator": mutator}
					errorsBefore[stage+"/"+mutator] = counterValue(t, errorsMetric, labels)
				}
			}

			handler.Handle(context.Background(), tt.req)

			assert.InDelta(t, requestsBefore+1, counterValue(t, requestsMetric, map[string]string{}), 0)
			for _, stage := range []string{"decode", "namespace_lookup", "mutate", "marshal"} {
				for _, mutator := range []string{"", "first", "second", "stub"} {
					labels := map[string]string{"stage": stage, "mutator": mutator}
					expected := errorsBefore[stage+"/"+mutator]
					if assert.ObjectsAreEqual(tt.errorLabels, labels) {
						expected++
					}
					assert.InDelta(t, expected, counterValue(t, errorsMetric, labels), 0, "stage %q mutator %q", stage, mutator)
				}
			}
		})
	}
}
