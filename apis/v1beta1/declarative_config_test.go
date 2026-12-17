// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package v1beta1

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// TestDeclarativeConfigRoundTrips reads YAML testdata files (the format users
// write in a CR), converts them to JSON (the format the API server stores and
// the operator receives), unmarshals into typed Go structs, marshals back to
// JSON, and verifies that the round-trip is lossless. It also checks that the
// Yaml() method produces valid output for mounting via OTEL_CONFIG_FILE.
func TestDeclarativeConfigRoundTrips(t *testing.T) {
	dir := filepath.Join("testdata", "declarative_config")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)

	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".yaml" {
			continue
		}
		t.Run(e.Name(), func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			require.NoError(t, err)

			// YAML → generic map → JSON (simulates what the K8s API server does).
			var raw any
			require.NoError(t, yaml.Unmarshal(data, &raw))
			jsonBytes, err := json.Marshal(raw)
			require.NoError(t, err)

			// JSON → typed struct.
			cfg := &DeclarativeConfig{}
			require.NoError(t, json.Unmarshal(jsonBytes, cfg), "unmarshal failed")

			// Typed struct → JSON round-trip.
			out, err := json.Marshal(cfg)
			require.NoError(t, err, "marshal failed")
			assert.JSONEq(t, string(jsonBytes), string(out), "JSON round-trip mismatch")

			// Typed struct → YAML (for OTEL_CONFIG_FILE).
			yamlStr, err := cfg.Yaml()
			require.NoError(t, err, "YAML rendering failed")
			assert.Contains(t, yamlStr, "file_format:")
		})
	}
}

func TestDeclarativeConfigYamlNil(t *testing.T) {
	var cfg *DeclarativeConfig
	yamlStr, err := cfg.Yaml()
	require.NoError(t, err)
	assert.Empty(t, yamlStr)
}

func TestDeclarativeConfigDeepCopy(t *testing.T) {
	ratio := 0.25
	cfg := &DeclarativeConfig{
		FileFormat: "0.4",
		TracerProvider: &TracerProviderConfig{
			Sampler: &SDKSampler{
				TraceIDRatioBased: &TraceIDRatioBasedSampler{
					Ratio: &ratio,
				},
			},
		},
	}

	copied := cfg.DeepCopy()
	require.NotNil(t, copied)
	assert.Equal(t, cfg.FileFormat, copied.FileFormat)
	require.NotNil(t, copied.TracerProvider)
	require.NotNil(t, copied.TracerProvider.Sampler)
	require.NotNil(t, copied.TracerProvider.Sampler.TraceIDRatioBased)
	assert.InDelta(t, 0.25, *copied.TracerProvider.Sampler.TraceIDRatioBased.Ratio, 0.001)

	// Mutation of the copy must not affect the original.
	*copied.TracerProvider.Sampler.TraceIDRatioBased.Ratio = 0.5
	assert.InDelta(t, 0.25, *cfg.TracerProvider.Sampler.TraceIDRatioBased.Ratio, 0.001)
}

func TestDeclarativeConfigDeepCopyNil(t *testing.T) {
	var cfg *DeclarativeConfig
	assert.Nil(t, cfg.DeepCopy())
}

func TestDeclarativeConfigMarshalNil(t *testing.T) {
	var cfg *DeclarativeConfig
	out, err := cfg.MarshalJSON()
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(out))
}

func TestInstrumentationSpecWithDeclarativeConfig(t *testing.T) {
	input := `{
		"declarativeConfig": {
			"file_format": "0.4",
			"tracer_provider": {
				"processors": [{"batch": {"exporter": {"otlp_http": {"endpoint": "http://collector:4318"}}}}]
			}
		},
		"java": {
			"image": "ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-java:2.29.0"
		}
	}`

	spec := &InstrumentationSpec{}
	require.NoError(t, json.Unmarshal([]byte(input), spec))

	require.NotNil(t, spec.DeclarativeConfig)
	assert.Equal(t, "0.4", spec.DeclarativeConfig.FileFormat)
	assert.Nil(t, spec.EnvConfig)
	require.NotNil(t, spec.Java)
	assert.Equal(t, "ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-java:2.29.0", spec.Java.Image)

	out, err := json.Marshal(spec)
	require.NoError(t, err)

	var roundTripped map[string]any
	require.NoError(t, json.Unmarshal(out, &roundTripped))
	dc, ok := roundTripped["declarativeConfig"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "0.4", dc["file_format"])
}

func TestPullMetricExporterExtensions(t *testing.T) {
	input := `{
		"prometheus": {"host": "0.0.0.0", "port": 9090}
	}`

	exp := &PullMetricExporter{}
	require.NoError(t, json.Unmarshal([]byte(input), exp))

	require.NotNil(t, exp.Extensions)
	assert.Contains(t, exp.Extensions, "prometheus")

	out, err := json.Marshal(exp)
	require.NoError(t, err)
	assert.JSONEq(t, input, string(out))
}

func TestTextMapPropagatorExtensions(t *testing.T) {
	input := `{
		"tracecontext": {},
		"jaeger": {"option": true}
	}`

	p := &TextMapPropagator{}
	require.NoError(t, json.Unmarshal([]byte(input), p))

	require.NotNil(t, p.TraceContext)
	require.NotNil(t, p.Extensions)
	assert.Contains(t, p.Extensions, "jaeger")

	out, err := json.Marshal(p)
	require.NoError(t, err)
	assert.JSONEq(t, input, string(out))
}
