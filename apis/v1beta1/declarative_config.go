// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package v1beta1

import (
	"bytes"
	"encoding/json"
	"maps"

	"go.yaml.in/yaml/v3"
)

// marshalWithExtensions marshals known struct fields and merges in extension fields.
func marshalWithExtensions(known any, extensions map[string]json.RawMessage) ([]byte, error) {
	b, err := json.Marshal(known)
	if err != nil {
		return nil, err
	}
	if len(extensions) == 0 {
		return b, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	maps.Copy(m, extensions)
	return json.Marshal(m)
}

// unmarshalExtensions unmarshals a JSON object and returns keys not in knownKeys.
func unmarshalExtensions(data []byte, knownKeys ...string) (map[string]json.RawMessage, error) {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	for _, k := range knownKeys {
		delete(all, k)
	}
	if len(all) == 0 {
		return nil, nil
	}
	return all, nil
}

// DeclarativeConfig represents the OTel SDK declarative configuration.
// The operator serializes it to a YAML file and mounts it into the workload.
// See https://opentelemetry.io/docs/specs/otel/configuration/
//
// Typed Go fields cover all stable schema properties. Each extension-point
// type carries an Extensions field (map[string]json.RawMessage) that
// preserves /development properties and SDK plugin entries so they round-trip
// through the API server without loss. The +kubebuilder:pruning:PreserveUnknownFields
// marker on these types tells the CRD to accept the extra keys.
// +kubebuilder:pruning:PreserveUnknownFields
type DeclarativeConfig struct {
	// FileFormat is the OTel configuration schema version (e.g. "0.4", "1.0").
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	FileFormat string `json:"file_format"`

	// Disabled controls whether the SDK is disabled.
	// +optional
	Disabled *bool `json:"disabled,omitempty"`

	// LogLevel configures the log level of the SDK internal logger.
	// +optional
	LogLevel *string `json:"log_level,omitempty"`

	// AttributeLimits configures general attribute limits.
	// +optional
	AttributeLimits *AttributeLimitsConfig `json:"attribute_limits,omitempty"`

	// Resource configures resource for all signals.
	// +optional
	Resource *SDKResourceConfig `json:"resource,omitempty"`

	// Propagator configures text map context propagators.
	// +optional
	Propagator *PropagatorConfig `json:"propagator,omitempty"`

	// TracerProvider configures the tracer provider.
	// +optional
	TracerProvider *TracerProviderConfig `json:"tracer_provider,omitempty"`

	// MeterProvider configures the meter provider.
	// +optional
	MeterProvider *MeterProviderConfig `json:"meter_provider,omitempty"`

	// LoggerProvider configures the logger provider.
	// +optional
	LoggerProvider *LoggerProviderConfig `json:"logger_provider,omitempty"`

	// Distribution holds vendor-specific configuration.
	// +optional
	Distribution *AnyConfig `json:"distribution,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

var (
	_ json.Marshaler   = &DeclarativeConfig{}
	_ json.Unmarshaler = &DeclarativeConfig{}
)

func (d *DeclarativeConfig) UnmarshalJSON(data []byte) error {
	type alias DeclarativeConfig
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*d = DeclarativeConfig(a)
	ext, err := unmarshalExtensions(data,
		"file_format", "disabled", "log_level", "attribute_limits",
		"resource", "propagator", "tracer_provider", "meter_provider",
		"logger_provider", "distribution")
	if err != nil {
		return err
	}
	d.Extensions = ext
	return nil
}

func (d *DeclarativeConfig) MarshalJSON() ([]byte, error) {
	if d == nil {
		return []byte("{}"), nil
	}
	type alias DeclarativeConfig
	return marshalWithExtensions(alias(*d), d.Extensions)
}

// Yaml renders the declarative config as a YAML document suitable for mounting
// into a workload via OTEL_CONFIG_FILE.
func (d *DeclarativeConfig) Yaml() (string, error) {
	if d == nil {
		return "", nil
	}
	jsonBytes, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	var m any
	if err := json.Unmarshal(jsonBytes, &m); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(m); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// AttributeLimitsConfig configures general attribute limits.
type AttributeLimitsConfig struct {
	// +optional
	AttributeValueLengthLimit *int64 `json:"attribute_value_length_limit,omitempty"`
	// +optional
	AttributeValueDepthLimit *int64 `json:"attribute_value_depth_limit,omitempty"`
	// +optional
	AttributeCountLimit *int64 `json:"attribute_count_limit,omitempty"`
}

// --- Common types ---

// NameStringValuePair is a name-value pair where both are strings.
type NameStringValuePair struct {
	Name  string  `json:"name"`
	Value *string `json:"value"`
}

// IncludeExclude defines include/exclude filter patterns.
type IncludeExclude struct {
	// +optional
	Included []string `json:"included,omitempty"`
	// +optional
	Excluded []string `json:"excluded,omitempty"`
}

// HttpTls configures TLS for HTTP-based exporters.
type HttpTls struct {
	// +optional
	CAFile *string `json:"ca_file,omitempty"`
	// +optional
	KeyFile *string `json:"key_file,omitempty"`
	// +optional
	CertFile *string `json:"cert_file,omitempty"`
}

// GrpcTls configures TLS for gRPC-based exporters.
type GrpcTls struct {
	// +optional
	CAFile *string `json:"ca_file,omitempty"`
	// +optional
	KeyFile *string `json:"key_file,omitempty"`
	// +optional
	CertFile *string `json:"cert_file,omitempty"`
	// +optional
	Insecure *bool `json:"insecure,omitempty"`
}

// OtlpHttpExporterConfig configures an OTLP exporter with HTTP transport.
type OtlpHttpExporterConfig struct {
	// +optional
	Endpoint *string `json:"endpoint,omitempty"`
	// +optional
	TLS *HttpTls `json:"tls,omitempty"`
	// +optional
	Headers []NameStringValuePair `json:"headers,omitempty"`
	// +optional
	HeadersList *string `json:"headers_list,omitempty"`
	// +optional
	Compression *string `json:"compression,omitempty"`
	// +optional
	MaxRequestSize *int64 `json:"max_request_size,omitempty"`
	// +optional
	MaxResponseSize *int64 `json:"max_response_size,omitempty"`
	// +optional
	Timeout *int64 `json:"timeout,omitempty"`
	// +optional
	Encoding *string `json:"encoding,omitempty"`
}

// OtlpGrpcExporterConfig configures an OTLP exporter with gRPC transport.
type OtlpGrpcExporterConfig struct {
	// +optional
	Endpoint *string `json:"endpoint,omitempty"`
	// +optional
	TLS *GrpcTls `json:"tls,omitempty"`
	// +optional
	Headers []NameStringValuePair `json:"headers,omitempty"`
	// +optional
	HeadersList *string `json:"headers_list,omitempty"`
	// +optional
	Compression *string `json:"compression,omitempty"`
	// +optional
	MaxRequestSize *int64 `json:"max_request_size,omitempty"`
	// +optional
	MaxResponseSize *int64 `json:"max_response_size,omitempty"`
	// +optional
	Timeout *int64 `json:"timeout,omitempty"`
}

// ConsoleExporterConfig configures the console exporter.
type ConsoleExporterConfig struct{}

// --- Resource types ---

// SDKResourceConfig configures resource attributes for all signals.
type SDKResourceConfig struct {
	// +optional
	Attributes []AttributeNameValue `json:"attributes,omitempty"`
	// +optional
	AttributeFilter *IncludeExclude `json:"attribute_filter,omitempty"`
	// +optional
	SchemaURL *string `json:"schema_url,omitempty"`
	// +optional
	AttributesList *string `json:"attributes_list,omitempty"`
}

// AttributeNameValue defines a resource attribute name-value pair.
// The value can be a string, number, boolean, or array thereof.
//
// +kubebuilder:pruning:PreserveUnknownFields
type AttributeNameValue struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"-"`
	// +optional
	Type *string `json:"type,omitempty"`
}

func (a *AttributeNameValue) UnmarshalJSON(data []byte) error {
	type withValue struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
		Type  *string         `json:"type,omitempty"`
	}
	var v withValue
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	a.Name = v.Name
	a.Value = v.Value
	a.Type = v.Type
	return nil
}

func (a AttributeNameValue) MarshalJSON() ([]byte, error) {
	type withValue struct {
		Name  string          `json:"name"`
		Value json.RawMessage `json:"value"`
		Type  *string         `json:"type,omitempty"`
	}
	return json.Marshal(withValue(a))
}

// --- Propagator types ---

// PropagatorConfig configures text map context propagators.
type PropagatorConfig struct {
	// +optional
	Composite []TextMapPropagator `json:"composite,omitempty"`
	// +optional
	CompositeList *string `json:"composite_list,omitempty"`
}

// TextMapPropagator configures a text map propagator.
//
// +kubebuilder:pruning:PreserveUnknownFields
type TextMapPropagator struct {
	// +optional
	TraceContext *TraceContextPropagator `json:"tracecontext,omitempty"`
	// +optional
	Baggage *BaggagePropagator `json:"baggage,omitempty"`
	// +optional
	B3 *B3Propagator `json:"b3,omitempty"`
	// +optional
	B3Multi *B3MultiPropagator `json:"b3multi,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (t *TextMapPropagator) UnmarshalJSON(data []byte) error {
	type alias TextMapPropagator
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*t = TextMapPropagator(a)
	ext, err := unmarshalExtensions(data, "tracecontext", "baggage", "b3", "b3multi")
	if err != nil {
		return err
	}
	t.Extensions = ext
	return nil
}

func (t TextMapPropagator) MarshalJSON() ([]byte, error) {
	type alias TextMapPropagator
	return marshalWithExtensions(alias(t), t.Extensions)
}

// TraceContextPropagator enables the W3C TraceContext propagator.
type TraceContextPropagator struct{}

// BaggagePropagator enables the W3C Baggage propagator.
type BaggagePropagator struct{}

// B3Propagator enables the Zipkin B3 propagator.
type B3Propagator struct{}

// B3MultiPropagator enables the Zipkin B3 multi-header propagator.
type B3MultiPropagator struct{}

// --- TracerProvider types ---

// TracerProviderConfig configures the tracer provider.
type TracerProviderConfig struct {
	// +optional
	Processors []SpanProcessor `json:"processors,omitempty"`
	// +optional
	Limits *SpanLimits `json:"limits,omitempty"`
	// +optional
	Sampler *SDKSampler `json:"sampler,omitempty"`
	// +optional
	IDGenerator *IDGenerator `json:"id_generator,omitempty"`
}

// SDKSampler configures the trace sampler. Exactly one property should be set.
//
// +kubebuilder:pruning:PreserveUnknownFields
type SDKSampler struct {
	// +optional
	AlwaysOff *AlwaysOffSampler `json:"always_off,omitempty"`
	// +optional
	AlwaysOn *AlwaysOnSampler `json:"always_on,omitempty"`
	// +optional
	AlwaysRecord *AlwaysRecordSampler `json:"always_record,omitempty"`
	// +optional
	ParentBased *ParentBasedSampler `json:"parent_based,omitempty"`
	// +optional
	TraceIDRatioBased *TraceIDRatioBasedSampler `json:"trace_id_ratio_based,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (s *SDKSampler) UnmarshalJSON(data []byte) error {
	type alias SDKSampler
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*s = SDKSampler(a)
	ext, err := unmarshalExtensions(data,
		"always_off", "always_on", "always_record", "parent_based", "trace_id_ratio_based")
	if err != nil {
		return err
	}
	s.Extensions = ext
	return nil
}

func (s SDKSampler) MarshalJSON() ([]byte, error) {
	type alias SDKSampler
	return marshalWithExtensions(alias(s), s.Extensions)
}

// AlwaysOffSampler drops all spans.
type AlwaysOffSampler struct{}

// AlwaysOnSampler samples all spans.
type AlwaysOnSampler struct{}

// AlwaysRecordSampler records all spans but delegates the sampling decision.
type AlwaysRecordSampler struct {
	Root SDKSampler `json:"root"`
}

// ParentBasedSampler delegates the sampling decision to the parent span.
type ParentBasedSampler struct {
	// +optional
	Root *SDKSampler `json:"root,omitempty"`
	// +optional
	RemoteParentSampled *SDKSampler `json:"remote_parent_sampled,omitempty"`
	// +optional
	RemoteParentNotSampled *SDKSampler `json:"remote_parent_not_sampled,omitempty"`
	// +optional
	LocalParentSampled *SDKSampler `json:"local_parent_sampled,omitempty"`
	// +optional
	LocalParentNotSampled *SDKSampler `json:"local_parent_not_sampled,omitempty"`
}

// TraceIDRatioBasedSampler samples a fraction of traces.
type TraceIDRatioBasedSampler struct {
	// +optional
	Ratio *float64 `json:"ratio,omitempty"`
}

// SpanProcessor configures a span processor. Exactly one property should be set.
//
// +kubebuilder:pruning:PreserveUnknownFields
type SpanProcessor struct {
	// +optional
	Batch *BatchSpanProcessor `json:"batch,omitempty"`
	// +optional
	Simple *SimpleSpanProcessor `json:"simple,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (p *SpanProcessor) UnmarshalJSON(data []byte) error {
	type alias SpanProcessor
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*p = SpanProcessor(a)
	ext, err := unmarshalExtensions(data, "batch", "simple")
	if err != nil {
		return err
	}
	p.Extensions = ext
	return nil
}

func (p SpanProcessor) MarshalJSON() ([]byte, error) {
	type alias SpanProcessor
	return marshalWithExtensions(alias(p), p.Extensions)
}

// BatchSpanProcessor configures a batch span processor.
type BatchSpanProcessor struct {
	// +optional
	ScheduleDelay *int64 `json:"schedule_delay,omitempty"`
	// +optional
	ExportTimeout *int64 `json:"export_timeout,omitempty"`
	// +optional
	MaxQueueSize *int64 `json:"max_queue_size,omitempty"`
	// +optional
	MaxExportBatchSize *int64 `json:"max_export_batch_size,omitempty"`

	Exporter SpanExporter `json:"exporter"`
}

// SimpleSpanProcessor configures a simple span processor.
type SimpleSpanProcessor struct {
	Exporter SpanExporter `json:"exporter"`
}

// SpanExporter configures a span exporter. Exactly one property should be set.
//
// +kubebuilder:pruning:PreserveUnknownFields
type SpanExporter struct {
	// +optional
	OtlpHTTP *OtlpHttpExporterConfig `json:"otlp_http,omitempty"`
	// +optional
	OtlpGRPC *OtlpGrpcExporterConfig `json:"otlp_grpc,omitempty"`
	// +optional
	Console *ConsoleExporterConfig `json:"console,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (e *SpanExporter) UnmarshalJSON(data []byte) error {
	type alias SpanExporter
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*e = SpanExporter(a)
	ext, err := unmarshalExtensions(data, "otlp_http", "otlp_grpc", "console")
	if err != nil {
		return err
	}
	e.Extensions = ext
	return nil
}

func (e SpanExporter) MarshalJSON() ([]byte, error) {
	type alias SpanExporter
	return marshalWithExtensions(alias(e), e.Extensions)
}

// SpanLimits configures span attribute and event limits.
type SpanLimits struct {
	// +optional
	AttributeValueLengthLimit *int64 `json:"attribute_value_length_limit,omitempty"`
	// +optional
	AttributeValueDepthLimit *int64 `json:"attribute_value_depth_limit,omitempty"`
	// +optional
	AttributeCountLimit *int64 `json:"attribute_count_limit,omitempty"`
	// +optional
	EventCountLimit *int64 `json:"event_count_limit,omitempty"`
	// +optional
	LinkCountLimit *int64 `json:"link_count_limit,omitempty"`
	// +optional
	EventAttributeCountLimit *int64 `json:"event_attribute_count_limit,omitempty"`
	// +optional
	LinkAttributeCountLimit *int64 `json:"link_attribute_count_limit,omitempty"`
}

// IDGenerator configures the trace/span ID generator. Exactly one property should be set.
//
// +kubebuilder:pruning:PreserveUnknownFields
type IDGenerator struct {
	// +optional
	Random *RandomIDGenerator `json:"random,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (g *IDGenerator) UnmarshalJSON(data []byte) error {
	type alias IDGenerator
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*g = IDGenerator(a)
	ext, err := unmarshalExtensions(data, "random")
	if err != nil {
		return err
	}
	g.Extensions = ext
	return nil
}

func (g IDGenerator) MarshalJSON() ([]byte, error) {
	type alias IDGenerator
	return marshalWithExtensions(alias(g), g.Extensions)
}

// RandomIDGenerator generates random trace and span IDs.
type RandomIDGenerator struct{}

// --- MeterProvider types ---

// MeterProviderConfig configures the meter provider.
type MeterProviderConfig struct {
	// +optional
	Readers []SDKMetricReader `json:"readers,omitempty"`
	// +optional
	Views []View `json:"views,omitempty"`
	// +optional
	ExemplarFilter *string `json:"exemplar_filter,omitempty"`
}

// SDKMetricReader configures a metric reader. Exactly one property should be set.
type SDKMetricReader struct {
	// +optional
	Periodic *SDKPeriodicMetricReader `json:"periodic,omitempty"`
	// +optional
	Pull *PullMetricReader `json:"pull,omitempty"`
}

// SDKPeriodicMetricReader configures a periodic push-based metric reader.
type SDKPeriodicMetricReader struct {
	// +optional
	Interval *int64 `json:"interval,omitempty"`
	// +optional
	Timeout *int64 `json:"timeout,omitempty"`
	// +optional
	MaxExportBatchSize *int64 `json:"max_export_batch_size,omitempty"`

	Exporter PushMetricExporter `json:"exporter"`

	// +optional
	Producers []MetricProducer `json:"producers,omitempty"`
	// +optional
	CardinalityLimits *CardinalityLimits `json:"cardinality_limits,omitempty"`
}

// PullMetricReader configures a pull-based metric reader.
type PullMetricReader struct {
	Exporter PullMetricExporter `json:"exporter"`

	// +optional
	Producers []MetricProducer `json:"producers,omitempty"`
	// +optional
	CardinalityLimits *CardinalityLimits `json:"cardinality_limits,omitempty"`
}

// CardinalityLimits configures cardinality limits per instrument type.
type CardinalityLimits struct {
	// +optional
	Default *int64 `json:"default,omitempty"`
	// +optional
	Counter *int64 `json:"counter,omitempty"`
	// +optional
	Gauge *int64 `json:"gauge,omitempty"`
	// +optional
	Histogram *int64 `json:"histogram,omitempty"`
	// +optional
	ObservableCounter *int64 `json:"observable_counter,omitempty"`
	// +optional
	ObservableGauge *int64 `json:"observable_gauge,omitempty"`
	// +optional
	ObservableUpDownCounter *int64 `json:"observable_up_down_counter,omitempty"`
	// +optional
	UpDownCounter *int64 `json:"up_down_counter,omitempty"`
}

// PushMetricExporter configures a push-based metric exporter. Exactly one property should be set.
//
// +kubebuilder:pruning:PreserveUnknownFields
type PushMetricExporter struct {
	// +optional
	OtlpHTTP *OtlpHttpMetricExporter `json:"otlp_http,omitempty"`
	// +optional
	OtlpGRPC *OtlpGrpcMetricExporter `json:"otlp_grpc,omitempty"`
	// +optional
	Console *ConsoleMetricExporter `json:"console,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (e *PushMetricExporter) UnmarshalJSON(data []byte) error {
	type alias PushMetricExporter
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*e = PushMetricExporter(a)
	ext, err := unmarshalExtensions(data, "otlp_http", "otlp_grpc", "console")
	if err != nil {
		return err
	}
	e.Extensions = ext
	return nil
}

func (e PushMetricExporter) MarshalJSON() ([]byte, error) {
	type alias PushMetricExporter
	return marshalWithExtensions(alias(e), e.Extensions)
}

// PullMetricExporter configures a pull-based metric exporter. Exactly one property should be set.
//
// +kubebuilder:pruning:PreserveUnknownFields
type PullMetricExporter struct {
	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (e *PullMetricExporter) UnmarshalJSON(data []byte) error {
	ext, err := unmarshalExtensions(data)
	if err != nil {
		return err
	}
	e.Extensions = ext
	return nil
}

func (e PullMetricExporter) MarshalJSON() ([]byte, error) {
	if len(e.Extensions) == 0 {
		return []byte("{}"), nil
	}
	return json.Marshal(e.Extensions)
}

// MetricProducer configures a metric producer. Exactly one property should be set.
//
// +kubebuilder:pruning:PreserveUnknownFields
type MetricProducer struct {
	// Deprecated: OpenCensus compatibility is deprecated.
	// +optional
	OpenCensus *OpenCensusMetricProducer `json:"opencensus,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (p *MetricProducer) UnmarshalJSON(data []byte) error {
	type alias MetricProducer
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*p = MetricProducer(a)
	ext, err := unmarshalExtensions(data, "opencensus")
	if err != nil {
		return err
	}
	p.Extensions = ext
	return nil
}

func (p MetricProducer) MarshalJSON() ([]byte, error) {
	type alias MetricProducer
	return marshalWithExtensions(alias(p), p.Extensions)
}

// OpenCensusMetricProducer configures the OpenCensus metric producer.
//
// Deprecated: OpenCensus compatibility is deprecated.
type OpenCensusMetricProducer struct{}

// OtlpHttpMetricExporter configures an OTLP HTTP metric exporter.
type OtlpHttpMetricExporter struct {
	// +optional
	Endpoint *string `json:"endpoint,omitempty"`
	// +optional
	TLS *HttpTls `json:"tls,omitempty"`
	// +optional
	Headers []NameStringValuePair `json:"headers,omitempty"`
	// +optional
	HeadersList *string `json:"headers_list,omitempty"`
	// +optional
	Compression *string `json:"compression,omitempty"`
	// +optional
	MaxRequestSize *int64 `json:"max_request_size,omitempty"`
	// +optional
	MaxResponseSize *int64 `json:"max_response_size,omitempty"`
	// +optional
	Timeout *int64 `json:"timeout,omitempty"`
	// +optional
	Encoding *string `json:"encoding,omitempty"`
	// +optional
	TemporalityPreference *string `json:"temporality_preference,omitempty"`
	// +optional
	DefaultHistogramAggregation *string `json:"default_histogram_aggregation,omitempty"`
}

// OtlpGrpcMetricExporter configures an OTLP gRPC metric exporter.
type OtlpGrpcMetricExporter struct {
	// +optional
	Endpoint *string `json:"endpoint,omitempty"`
	// +optional
	TLS *GrpcTls `json:"tls,omitempty"`
	// +optional
	Headers []NameStringValuePair `json:"headers,omitempty"`
	// +optional
	HeadersList *string `json:"headers_list,omitempty"`
	// +optional
	Compression *string `json:"compression,omitempty"`
	// +optional
	MaxRequestSize *int64 `json:"max_request_size,omitempty"`
	// +optional
	MaxResponseSize *int64 `json:"max_response_size,omitempty"`
	// +optional
	Timeout *int64 `json:"timeout,omitempty"`
	// +optional
	TemporalityPreference *string `json:"temporality_preference,omitempty"`
	// +optional
	DefaultHistogramAggregation *string `json:"default_histogram_aggregation,omitempty"`
}

// ConsoleMetricExporter configures the console metric exporter.
type ConsoleMetricExporter struct {
	// +optional
	TemporalityPreference *string `json:"temporality_preference,omitempty"`
	// +optional
	DefaultHistogramAggregation *string `json:"default_histogram_aggregation,omitempty"`
}

// View configures a metric view with selector and stream configuration.
type View struct {
	Selector ViewSelector `json:"selector"`
	Stream   ViewStream   `json:"stream"`
}

// ViewSelector selects instruments to apply a view to.
type ViewSelector struct {
	// +optional
	InstrumentName *string `json:"instrument_name,omitempty"`
	// +optional
	InstrumentType *string `json:"instrument_type,omitempty"`
	// +optional
	Unit *string `json:"unit,omitempty"`
	// +optional
	MeterName *string `json:"meter_name,omitempty"`
	// +optional
	MeterVersion *string `json:"meter_version,omitempty"`
	// +optional
	MeterSchemaURL *string `json:"meter_schema_url,omitempty"`
}

// ViewStream configures the resulting metric stream.
type ViewStream struct {
	// +optional
	Name *string `json:"name,omitempty"`
	// +optional
	Description *string `json:"description,omitempty"`
	// +optional
	Aggregation *Aggregation `json:"aggregation,omitempty"`
	// +optional
	AggregationCardinalityLimit *int64 `json:"aggregation_cardinality_limit,omitempty"`
	// +optional
	AttributeKeys *IncludeExclude `json:"attribute_keys,omitempty"`
}

// Aggregation configures the aggregation for a metric stream. Exactly one property should be set.
type Aggregation struct {
	// +optional
	Default *DefaultAggregation `json:"default,omitempty"`
	// +optional
	Drop *DropAggregation `json:"drop,omitempty"`
	// +optional
	ExplicitBucketHistogram *ExplicitBucketHistogramAggregation `json:"explicit_bucket_histogram,omitempty"`
	// +optional
	Base2ExponentialBucketHistogram *Base2ExponentialBucketHistogramAggregation `json:"base2_exponential_bucket_histogram,omitempty"`
	// +optional
	LastValue *LastValueAggregation `json:"last_value,omitempty"`
	// +optional
	Sum *SumAggregation `json:"sum,omitempty"`
}

// DefaultAggregation uses the instrument kind default.
type DefaultAggregation struct{}

// DropAggregation drops all measurements.
type DropAggregation struct{}

// LastValueAggregation collects the last measurement.
type LastValueAggregation struct{}

// SumAggregation collects the arithmetic sum of measurements.
type SumAggregation struct{}

// ExplicitBucketHistogramAggregation configures explicit bucket boundaries.
type ExplicitBucketHistogramAggregation struct {
	// +optional
	Boundaries []float64 `json:"boundaries,omitempty"`
	// +optional
	RecordMinMax *bool `json:"record_min_max,omitempty"`
}

// Base2ExponentialBucketHistogramAggregation configures exponential histogram buckets.
type Base2ExponentialBucketHistogramAggregation struct {
	// +optional
	MaxScale *int64 `json:"max_scale,omitempty"`
	// +optional
	MaxSize *int64 `json:"max_size,omitempty"`
	// +optional
	RecordMinMax *bool `json:"record_min_max,omitempty"`
}

// --- LoggerProvider types ---

// LoggerProviderConfig configures the logger provider.
type LoggerProviderConfig struct {
	// +optional
	Processors []LogRecordProcessor `json:"processors,omitempty"`
	// +optional
	Limits *LogRecordLimits `json:"limits,omitempty"`
}

// LogRecordProcessor configures a log record processor. Exactly one property should be set.
//
// +kubebuilder:pruning:PreserveUnknownFields
type LogRecordProcessor struct {
	// +optional
	Batch *BatchLogRecordProcessor `json:"batch,omitempty"`
	// +optional
	Simple *SimpleLogRecordProcessor `json:"simple,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (p *LogRecordProcessor) UnmarshalJSON(data []byte) error {
	type alias LogRecordProcessor
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*p = LogRecordProcessor(a)
	ext, err := unmarshalExtensions(data, "batch", "simple")
	if err != nil {
		return err
	}
	p.Extensions = ext
	return nil
}

func (p LogRecordProcessor) MarshalJSON() ([]byte, error) {
	type alias LogRecordProcessor
	return marshalWithExtensions(alias(p), p.Extensions)
}

// BatchLogRecordProcessor configures a batch log record processor.
type BatchLogRecordProcessor struct {
	// +optional
	ScheduleDelay *int64 `json:"schedule_delay,omitempty"`
	// +optional
	ExportTimeout *int64 `json:"export_timeout,omitempty"`
	// +optional
	MaxQueueSize *int64 `json:"max_queue_size,omitempty"`
	// +optional
	MaxExportBatchSize *int64 `json:"max_export_batch_size,omitempty"`

	Exporter LogRecordExporter `json:"exporter"`
}

// SimpleLogRecordProcessor configures a simple log record processor.
type SimpleLogRecordProcessor struct {
	Exporter LogRecordExporter `json:"exporter"`
}

// LogRecordExporter configures a log record exporter. Exactly one property should be set.
//
// +kubebuilder:pruning:PreserveUnknownFields
type LogRecordExporter struct {
	// +optional
	OtlpHTTP *OtlpHttpExporterConfig `json:"otlp_http,omitempty"`
	// +optional
	OtlpGRPC *OtlpGrpcExporterConfig `json:"otlp_grpc,omitempty"`
	// +optional
	Console *ConsoleExporterConfig `json:"console,omitempty"`

	// Extensions holds /development experimental properties and SDK extension plugins.
	Extensions map[string]json.RawMessage `json:"-"`
}

func (e *LogRecordExporter) UnmarshalJSON(data []byte) error {
	type alias LogRecordExporter
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*e = LogRecordExporter(a)
	ext, err := unmarshalExtensions(data, "otlp_http", "otlp_grpc", "console")
	if err != nil {
		return err
	}
	e.Extensions = ext
	return nil
}

func (e LogRecordExporter) MarshalJSON() ([]byte, error) {
	type alias LogRecordExporter
	return marshalWithExtensions(alias(e), e.Extensions)
}

// LogRecordLimits configures log record attribute limits.
type LogRecordLimits struct {
	// +optional
	AttributeValueLengthLimit *int64 `json:"attribute_value_length_limit,omitempty"`
	// +optional
	AttributeValueDepthLimit *int64 `json:"attribute_value_depth_limit,omitempty"`
	// +optional
	AttributeCountLimit *int64 `json:"attribute_count_limit,omitempty"`
}
