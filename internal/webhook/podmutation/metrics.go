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
)

// Metrics holds the metrics of the pod mutation webhook.
// +kubebuilder:object:generate=false
type Metrics struct {
	// errors counts requests that failed. The mutator attribute is only set for the mutate stage.
	errors metric.Int64Counter
}

// NewMetrics creates the pod mutation metrics using the given meter provider.
func NewMetrics(prv metric.MeterProvider) (*Metrics, error) {
	errorsCounter, err := prv.Meter(meterName).Int64Counter(
		errorsMetricName,
		metric.WithDescription("Number of pod admission requests the pod mutation webhook failed to handle, by stage and mutator."),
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
