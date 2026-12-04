// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package podmutation

import (
	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
)

// Values of the stage label on the pod mutation error metric.
const (
	stageDecode          = "decode"
	stageNamespaceLookup = "namespace_lookup"
	stageMutate          = "mutate"
	stageMarshal         = "marshal"
)

var (
	// requestsTotal counts every pod admission request the webhook handles.
	requestsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "opentelemetry_operator_pod_mutation_requests_total",
		Help: "Number of pod admission requests handled by the pod mutation webhook.",
	})

	// errorsTotal counts requests that failed. The mutator label is only set for the mutate stage.
	errorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "opentelemetry_operator_pod_mutation_errors_total",
		Help: "Number of pod admission requests the pod mutation webhook failed to handle, by stage and mutator.",
	}, []string{"stage", "mutator"})
)

func init() {
	metrics.Registry.MustRegister(requestsTotal, errorsTotal)
}

func recordError(stage, mutator string) {
	errorsTotal.WithLabelValues(stage, mutator).Inc()
}
