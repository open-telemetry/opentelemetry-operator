// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

//go:build e2e

package instrumentation

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/pdata/pmetric"
	"go.opentelemetry.io/collector/pdata/ptrace"
	corev1 "k8s.io/api/core/v1"

	"github.com/open-telemetry/opentelemetry-operator/internal/testing/e2e"
)

// injectorEnv enables TestInjectorInstrumentation. The test needs an operator running
// with the operator.autoinstrumentation.injector feature gate and agent images that ship
// the injector, so it only runs when `make e2e-instrumentation-injector-go` sets this to true.
const injectorEnv = "INSTRUMENTATION_INJECTOR"

// injectorLib is the file name of the opentelemetry-injector shared object.
const injectorLib = "libotelinject.so"

// injectorTestCases are the scenarios whose agent the opentelemetry-injector activates
// when the feature gate is on. The pod shape in this mode is asserted by the chainsaw
// tests in tests/e2e-instrumentation-injector.
var injectorTestCases = []testCase{
	{
		name:            "dotnet",
		instrumentation: "instrumentation-dotnet.yaml",
		app:             "app-dotnet.yaml",
		initContainers:  []string{"opentelemetry-auto-instrumentation-dotnet"},
		span: &e2e.SpanMatch{
			Resource:       map[string]string{"telemetry.sdk.language": "dotnet"},
			Attrs:          []e2e.AttrMatch{httpMethodGet, httpStatus200, urlPath("/rolldice")},
			Kind:           ptrace.SpanKindServer,
			StatusNotError: true,
		},
		metric: &e2e.MetricMatch{
			NamesAnyOf: []string{"process.cpu.time"},
			Resource:   map[string]string{"telemetry.sdk.language": "dotnet"},
			Type:       pmetric.MetricTypeSum,
			Unit:       "s",
			NonZero:    true,
		},
	},
}

func TestInjectorInstrumentation(t *testing.T) {
	if os.Getenv(injectorEnv) != "true" {
		t.Skipf("%s is not set to true", injectorEnv)
	}
	for key, name := range instrumentationImageEnv {
		require.NotEmpty(t, instrumentationImages[key], "%s must name an image built from autoinstrumentation/, which ships the injector", name)
	}
	for _, tc := range injectorTestCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			podCheck := tc.podCheck
			tc.podCheck = func(t *testing.T, pod *corev1.Pod) {
				assert.True(t, preloadsInjector(pod), "pod %s: no container has %s in LD_PRELOAD; is the operator running with the injector feature gate?", pod.Name, injectorLib)
				if podCheck != nil {
					podCheck(t, pod)
				}
			}
			testenv.Test(t, instrumentationFeature(tc, nil))
		})
	}
}

// preloadsInjector reports whether a container of the pod loads the injector through
// LD_PRELOAD. Without it, the operator runs without the feature gate and activates the
// agent through runtime-specific environment variables instead.
func preloadsInjector(pod *corev1.Pod) bool {
	for _, c := range pod.Spec.Containers {
		for _, env := range c.Env {
			if env.Name == "LD_PRELOAD" && slices.ContainsFunc(strings.Split(env.Value, ":"), func(path string) bool {
				return strings.HasSuffix(path, "/"+injectorLib)
			}) {
				return true
			}
		}
	}
	return false
}
