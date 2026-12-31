// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package podmutation

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const (
	meterName = "pod-mutation-metrics"

	// errorsMetricName is exported by the Prometheus exporter as
	// opentelemetry_operator_pod_mutation_errors_total.
	errorsMetricName = "opentelemetry_operator_pod_mutation_errors"
)

// Values of the stage attribute on the pod mutation error metric.
const (
	stageDecode          = "decode"
	stageNamespaceLookup = "namespace_lookup"
	stageMutate          = "mutate"
	stageMarshal         = "marshal"
	// stageSkipped is for requests a mutator skipped because of a misconfiguration
	// that it only logs, so the pod is created unchanged and no error is returned.
	stageSkipped = "skipped"
)

// Values of the reason attribute for the skipped stage.
const (
	SkipReasonNoCollector         = "no_collector"
	SkipReasonMultipleCollectors  = "multiple_collectors"
	SkipReasonCollectorNotSidecar = "collector_not_sidecar"
	SkipReasonLanguageNotEnabled  = "language_not_enabled"
	SkipReasonInvalidContainers   = "invalid_containers"
)

type metricsKey struct{}

// withMetrics returns a context that lets mutators report skips through RecordSkipped.
func withMetrics(ctx context.Context, m *Metrics) context.Context {
	return context.WithValue(ctx, metricsKey{}, m)
}

// RecordSkipped counts a request that a mutator skipped without returning an error.
// It does nothing when the context does not come from the pod mutation webhook.
func RecordSkipped(ctx context.Context, mutator, reason string) {
	if m, ok := ctx.Value(metricsKey{}).(*Metrics); ok && m != nil {
		m.recordError(ctx, stageSkipped, attribute.String("mutator", mutator), attribute.String("reason", reason))
	}
}

// Metrics holds the metrics of the pod mutation webhook.
// +kubebuilder:object:generate=false
type Metrics struct {
	// errors counts requests that failed. The mutator attribute is set for the mutate and skipped stages, the reason attribute only for the skipped stage.
	errors metric.Int64Counter
}

// NewMetrics creates the pod mutation metrics using the given meter provider.
func NewMetrics(prv metric.MeterProvider) (*Metrics, error) {
	errorsCounter, err := prv.Meter(meterName).Int64Counter(
		errorsMetricName,
		metric.WithDescription("Number of pod admission requests the pod mutation webhook failed to handle or a mutator skipped because of a misconfiguration, by stage and mutator."),
	)
	if err != nil {
		return nil, err
	}
	return &Metrics{errors: errorsCounter}, nil
}

func (m *Metrics) recordError(ctx context.Context, stage string, attrs ...attribute.KeyValue) {
	m.errors.Add(ctx, 1, metric.WithAttributes(append(attrs, attribute.String("stage", stage))...))
}

func (m *Metrics) recordMutateError(ctx context.Context, mutator string) {
	m.recordError(ctx, stageMutate, attribute.String("mutator", mutator))
}
