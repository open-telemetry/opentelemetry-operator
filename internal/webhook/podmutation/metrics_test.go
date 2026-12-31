// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package podmutation_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	admv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	. "github.com/open-telemetry/opentelemetry-operator/internal/webhook/podmutation"
	"github.com/open-telemetry/opentelemetry-operator/pkg/sidecar"
)

type stubMutator struct {
	name string
	err  error
	// skipReason is reported through RecordSkipped when set.
	skipReason string
}

func (s stubMutator) Name() string { return s.name }

func (s stubMutator) Mutate(ctx context.Context, _ corev1.Namespace, pod corev1.Pod) (corev1.Pod, error) {
	if s.skipReason != "" {
		RecordSkipped(ctx, s.name, s.skipReason)
	}
	return pod, s.err
}

func testMetrics(t *testing.T) *Metrics {
	t.Helper()
	m, err := NewMetrics(noop.NewMeterProvider())
	require.NoError(t, err)
	return m
}

// collectErrors returns the attributes of every error series and its value.
func collectErrors(t *testing.T, reader sdkmetric.Reader) map[attribute.Distinct]int64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &rm))
	got := map[attribute.Distinct]int64{}
	for _, sm := range rm.ScopeMetrics {
		assert.Equal(t, "pod-mutation-metrics", sm.Scope.Name)
		for _, m := range sm.Metrics {
			assert.Equal(t, "opentelemetry_operator_pod_mutation_errors", m.Name)
			sum, ok := m.Data.(metricdata.Sum[int64])
			require.True(t, ok)
			assert.True(t, sum.IsMonotonic)
			for _, dp := range sum.DataPoints {
				got[dp.Attributes.Equivalent()] = dp.Value
			}
		}
	}
	return got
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
		// errorAttrs is the only error series expected, with value one, or nil if the request succeeds.
		errorAttrs []attribute.KeyValue
	}{
		{
			name:     "successful request",
			req:      validReq,
			mutators: []PodMutator{stubMutator{name: "stub"}},
		},
		{
			name:       "request that cannot be decoded",
			req:        admission.Request{},
			errorAttrs: []attribute.KeyValue{attribute.String("stage", "decode")},
		},
		{
			name:       "namespace does not exist",
			req:        missingNamespaceReq,
			errorAttrs: []attribute.KeyValue{attribute.String("stage", "namespace_lookup")},
		},
		{
			name: "mutator fails",
			req:  validReq,
			mutators: []PodMutator{
				stubMutator{name: "first"},
				stubMutator{name: "second", err: errors.New("mutation failed")},
			},
			errorAttrs: []attribute.KeyValue{attribute.String("stage", "mutate"), attribute.String("mutator", "second")},
		},
		{
			name: "mutator skips without an error",
			req:  validReq,
			mutators: []PodMutator{
				stubMutator{name: "first", skipReason: SkipReasonNoCollector},
			},
			errorAttrs: []attribute.KeyValue{
				attribute.String("stage", "skipped"),
				attribute.String("mutator", "first"),
				attribute.String("reason", "no_collector"),
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reader := sdkmetric.NewManualReader()
			m, err := NewMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
			require.NoError(t, err)
			handler := NewWebhookHandler(config.New(), logger, admission.NewDecoder(scheme.Scheme), k8sClient, tt.mutators, m)

			handler.Handle(context.Background(), tt.req)

			want := map[attribute.Distinct]int64{}
			if tt.errorAttrs != nil {
				set := attribute.NewSet(tt.errorAttrs...)
				want[set.Equivalent()] = 1
			}
			assert.Equal(t, want, collectErrors(t, reader))
		})
	}
}

// The metric is exported to Prometheus through the exporter set up in internal/metrics.
func TestPodMutationErrorsExportedName(t *testing.T) {
	registry := prometheus.NewRegistry()
	exporter, err := otelprom.New(otelprom.WithRegisterer(registry))
	require.NoError(t, err)
	m, err := NewMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter)))
	require.NoError(t, err)
	handler := NewWebhookHandler(config.New(), logger, admission.NewDecoder(scheme.Scheme), k8sClient, nil, m)

	handler.Handle(context.Background(), admission.Request{})

	families, err := registry.Gather()
	require.NoError(t, err)
	found := false
	for _, family := range families {
		if family.GetName() != "opentelemetry_operator_pod_mutation_errors_total" {
			continue
		}
		found = true
		require.Len(t, family.GetMetric(), 1)
		labels := map[string]string{}
		for _, l := range family.GetMetric()[0].GetLabel() {
			labels[l.GetName()] = l.GetValue()
		}
		assert.Equal(t, "decode", labels["stage"])
		assert.NotContains(t, labels, "mutator")
		assert.InDelta(t, 1, family.GetMetric()[0].GetCounter().GetValue(), 0)
	}
	assert.True(t, found)
}

func TestRecordSkippedWithoutWebhookContext(t *testing.T) {
	assert.NotPanics(t, func() { RecordSkipped(context.Background(), "sidecar", SkipReasonNoCollector) })
}

// A sidecar request with no collector to select is logged by the mutator, not returned.
func TestSidecarMissingCollectorIsCounted(t *testing.T) {
	ns := corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "pod-mutation-skipped"}}
	require.NoError(t, k8sClient.Create(context.Background(), &ns))
	t.Cleanup(func() { _ = k8sClient.Delete(context.Background(), &ns) })

	encoded, err := json.Marshal(corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name:        "p",
		Annotations: map[string]string{"sidecar.opentelemetry.io/inject": "true"},
	}})
	require.NoError(t, err)
	req := admission.Request{AdmissionRequest: admv1.AdmissionRequest{
		Namespace: ns.Name,
		Object:    runtime.RawExtension{Raw: encoded},
	}}

	reader := sdkmetric.NewManualReader()
	m, err := NewMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)))
	require.NoError(t, err)
	mutators := []PodMutator{sidecar.NewMutator(logger, config.New(), k8sClient)}
	handler := NewWebhookHandler(config.New(), logger, admission.NewDecoder(scheme.Scheme), k8sClient, mutators, m)

	resp := handler.Handle(context.Background(), req)

	assert.True(t, resp.Allowed)
	want := attribute.NewSet(
		attribute.String("stage", "skipped"),
		attribute.String("mutator", "sidecar"),
		attribute.String("reason", "no_collector"),
	)
	assert.Equal(t, map[attribute.Distinct]int64{want.Equivalent(): 1}, collectErrors(t, reader))
}
