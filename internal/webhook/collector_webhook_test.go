// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package webhook_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-logr/logr"
	go_yaml "github.com/goccy/go-yaml"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	admissionv1 "k8s.io/api/admission/v1"
	appsv1 "k8s.io/api/apps/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	authv1 "k8s.io/api/authorization/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"
	kubeTesting "k8s.io/client-go/testing"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/certmanager"
	autoRBAC "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/targetallocator"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/fips"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	collectorManifests "github.com/open-telemetry/opentelemetry-operator/internal/manifests/collector"
	"github.com/open-telemetry/opentelemetry-operator/internal/otelconfig"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/webhook"
)

var testScheme = scheme.Scheme

func TestValidate(t *testing.T) {
	tests := []struct {
		name          string
		collector     v1beta1.OpenTelemetryCollector
		warnings      []string
		err           string
		shouldFailSar bool
	}{
		{
			name: "Test ",
			collector: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: v1beta1.Config{
						Processors: &v1beta1.AnyConfig{
							Object: map[string]any{
								"batch": nil,
								"foo":   nil,
							},
						},
						Extensions: &v1beta1.AnyConfig{
							Object: map[string]any{
								"foo": nil,
							},
						},
					},
				},
			},

			warnings: []string{
				"Collector config spec.config has null objects: extensions.foo:, processors.batch:, processors.foo:. For compatibility with other tooling, such as kustomize and kubectl edit, it is recommended to use empty objects e.g. batch: {}.",
			},
		},
		{
			name: "telemetry the operator can't parse",
			collector: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: v1beta1.Config{
						Service: v1beta1.Service{
							Telemetry: &v1beta1.AnyConfig{
								Object: map[string]any{
									"metrics": "x",
								},
							},
						},
					},
				},
			},
			warnings: []string{
				"spec.config.service.telemetry could not be parsed, so the operator did not apply its defaults to it: failed to unmarshal telemetry configuration: json: cannot unmarshal string into Go struct field Telemetry.metrics of type otelconfig.MetricsConfig",
			},
		},
	}

	bv := func(_ context.Context, collector v1beta1.OpenTelemetryCollector) admission.Warnings {
		var warnings admission.Warnings
		cfg := config.Config{
			CollectorImage:       "default-collector",
			TargetAllocatorImage: "default-ta-allocator",
		}
		params := manifests.Params{
			Log:     logr.Discard(),
			Config:  cfg,
			OtelCol: collector,
		}
		_, err := collectorManifests.Build(params)
		if err != nil {
			warnings = append(warnings, err.Error())
			return warnings
		}
		return nil
	}

	for _, tt := range tests {
		test := tt
		cfg := config.Config{
			CollectorImage:       "default-collector",
			TargetAllocatorImage: "default-ta-allocator",
		}
		webhook := webhook.NewCollectorWebhook(
			logr.Discard(),
			testScheme,
			cfg,
			getReviewer(test.shouldFailSar),
			nil,
			nil,
			bv,
			nil,
		)
		t.Run(tt.name, func(t *testing.T) {
			tt := tt
			warnings, err := webhook.Validate(context.Background(), &tt.collector)
			if tt.err == "" {
				require.NoError(t, err)
			} else {
				assert.Equal(t, tt.err, err.Error())
			}
			assert.ElementsMatch(t, tt.warnings, warnings)
		})
	}
}

func TestCollectorDefaultingWebhook(t *testing.T) {
	one := int32(1)
	five := int32(5)
	defaultCPUTarget := int32(90)

	if err := v1beta1.AddToScheme(testScheme); err != nil {
		fmt.Printf("failed to register scheme: %v", err)
		os.Exit(1)
	}

	tests := []struct {
		name          string
		otelcol       v1beta1.OpenTelemetryCollector
		expected      v1beta1.OpenTelemetryCollector
		shouldFailSar bool
	}{
		{
			name: "update config defaults",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: func() v1beta1.Config {
						const input = `{"receivers":{"otlp":{"protocols":{"grpc":null,"http":null}}},"exporters":{"debug":null},"service":{"pipelines":{"traces":{"receivers":["otlp"],"exporters":["debug"]}}}}`
						var cfg v1beta1.Config
						require.NoError(t, go_yaml.Unmarshal([]byte(input), &cfg))
						return cfg
					}(),
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						ManagementState: v1beta1.ManagementStateManaged,
						Replicas:        &one,
					},
					Mode:            v1beta1.ModeDeployment,
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
					Config: func() v1beta1.Config {
						const input = `{"receivers":{"otlp":{"protocols":{"grpc":{"endpoint":"0.0.0.0:4317"},"http":{"endpoint":"0.0.0.0:4318"}}}},"exporters":{"debug":null},"service":{"telemetry":{"metrics":{"readers":[{"pull":{"exporter":{"prometheus":{"host":"0.0.0.0","port":8888}}}}]}},"pipelines":{"traces":{"receivers":["otlp"],"exporters":["debug"]}}}}`
						var cfg v1beta1.Config
						require.NoError(t, go_yaml.Unmarshal([]byte(input), &cfg))
						// This is a workaround to avoid the type mismatch because how go-yaml unmarshals
						cfg.Service.Telemetry.Object["metrics"].(map[string]any)["readers"].([]any)[0].(map[string]any)["pull"].(map[string]any)["exporter"].(map[string]any)["prometheus"].(map[string]any)["port"] = int32(8888)
						return cfg
					}(),
				},
			},
		},
		{
			name: "update config defaults, leave other fields alone",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: func() v1beta1.Config {
						const input = `{"receivers":{"otlp":{"protocols":{"grpc":{"headers":{"example":"another"}},"http":{"endpoint":"0.0.0.0:4000"}}}},"exporters":{"debug":null},"service":{"telemetry":{"metrics":{"readers":[{"pull":{"exporter":{"prometheus":{"host":"localhost","port":9999}}}}]}},"pipelines":{"traces":{"receivers":["otlp"],"exporters":["debug"]}}}}`
						var cfg v1beta1.Config
						require.NoError(t, go_yaml.Unmarshal([]byte(input), &cfg))
						return cfg
					}(),
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						ManagementState: v1beta1.ManagementStateManaged,
						Replicas:        &one,
					},
					Mode:            v1beta1.ModeDeployment,
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
					Config: func() v1beta1.Config {
						const input = `{"receivers":{"otlp":{"protocols":{"grpc":{"endpoint":"0.0.0.0:4317","headers":{"example":"another"}},"http":{"endpoint":"0.0.0.0:4000"}}}},"exporters":{"debug":null},"service":{"telemetry":{"metrics":{"readers":[{"pull":{"exporter":{"prometheus":{"host":"localhost","port":9999}}}}]}},"pipelines":{"traces":{"receivers":["otlp"],"exporters":["debug"]}}}}`
						var cfg v1beta1.Config
						require.NoError(t, go_yaml.Unmarshal([]byte(input), &cfg))
						return cfg
					}(),
				},
			},
		},
		{
			name:    "all fields default",
			otelcol: v1beta1.OpenTelemetryCollector{},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						ManagementState: v1beta1.ManagementStateManaged,
						Replicas:        &one,
					},
					Mode:            v1beta1.ModeDeployment,
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
				},
			},
		},
		{
			name: "provided values in spec",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode:            v1beta1.ModeSidecar,
					UpgradeStrategy: "adhoc",
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas: &five,
					},
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode:            v1beta1.ModeSidecar,
					UpgradeStrategy: "adhoc",
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:        &five,
						ManagementState: v1beta1.ManagementStateManaged,
					},
				},
			},
		},
		{
			name: "doesn't override unmanaged",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode:            v1beta1.ModeSidecar,
					UpgradeStrategy: "adhoc",
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:        &five,
						ManagementState: v1beta1.ManagementStateUnmanaged,
					},
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode:            v1beta1.ModeSidecar,
					UpgradeStrategy: "adhoc",
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:        &five,
						ManagementState: v1beta1.ManagementStateUnmanaged,
					},
				},
			},
		},
		{
			name: "Setting Autoscaler MaxReplicas",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &five,
						MinReplicas: &one,
					},
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode:            v1beta1.ModeDeployment,
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:        &one,
						ManagementState: v1beta1.ManagementStateManaged,
					},
					Autoscaler: &v1beta1.AutoscalerSpec{
						TargetCPUUtilization: &defaultCPUTarget,
						MaxReplicas:          &five,
						MinReplicas:          &one,
					},
				},
			},
		},
		{
			name: "Missing route termination",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					Ingress: v1beta1.Ingress{
						Type: v1beta1.IngressTypeRoute,
					},
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						ManagementState: v1beta1.ManagementStateManaged,
						Replicas:        &one,
					},
					Ingress: v1beta1.Ingress{
						Type: v1beta1.IngressTypeRoute,
						Route: v1beta1.OpenShiftRoute{
							Termination: v1beta1.TLSRouteTerminationTypeEdge,
						},
					},
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
				},
			},
		},
		{
			name: "Defined PDB for collector",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						PodDisruptionBudget: &v1beta1.PodDisruptionBudgetSpec{
							MinAvailable: &intstr.IntOrString{
								Type:   intstr.String,
								StrVal: "10%",
							},
						},
					},
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:        &one,
						ManagementState: v1beta1.ManagementStateManaged,
						PodDisruptionBudget: &v1beta1.PodDisruptionBudgetSpec{
							MinAvailable: &intstr.IntOrString{
								Type:   intstr.String,
								StrVal: "10%",
							},
						},
					},
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
				},
			},
		},
		{
			name: "Defined PDB for target allocator",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:            true,
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyConsistentHashing,
						PodDisruptionBudget: &v1beta1.PodDisruptionBudgetSpec{
							MinAvailable: &intstr.IntOrString{
								Type:   intstr.String,
								StrVal: "10%",
							},
						},
					},
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:        &one,
						ManagementState: v1beta1.ManagementStateManaged,
					},
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:            true,
						Replicas:           &one,
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyConsistentHashing,
						PodDisruptionBudget: &v1beta1.PodDisruptionBudgetSpec{
							MinAvailable: &intstr.IntOrString{
								Type:   intstr.String,
								StrVal: "10%",
							},
						},
					},
				},
			},
		},
		{
			name: "Defined PDB for target allocator per-node",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:            true,
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyPerNode,
						PodDisruptionBudget: &v1beta1.PodDisruptionBudgetSpec{
							MinAvailable: &intstr.IntOrString{
								Type:   intstr.String,
								StrVal: "10%",
							},
						},
					},
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:        &one,
						ManagementState: v1beta1.ManagementStateManaged,
					},
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:            true,
						Replicas:           &one,
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyPerNode,
						PodDisruptionBudget: &v1beta1.PodDisruptionBudgetSpec{
							MinAvailable: &intstr.IntOrString{
								Type:   intstr.String,
								StrVal: "10%",
							},
						},
					},
				},
			},
		},
		{
			name: "Undefined PDB for target allocator and consistent-hashing strategy",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:            true,
						Replicas:           &one,
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyConsistentHashing,
					},
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:        &one,
						ManagementState: v1beta1.ManagementStateManaged,
					},
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:            true,
						Replicas:           &one,
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyConsistentHashing,
					},
				},
			},
		},
		{
			name: "Undefined PDB for target allocator and not consistent-hashing strategy",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:            true,
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyLeastWeighted,
					},
				},
			},
			expected: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{},
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:        &one,
						ManagementState: v1beta1.ManagementStateManaged,
					},
					UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:            true,
						Replicas:           &one,
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyLeastWeighted,
					},
				},
			},
		},
	}

	bv := func(_ context.Context, collector v1beta1.OpenTelemetryCollector) admission.Warnings {
		var warnings admission.Warnings
		cfg := config.Config{
			CollectorImage:       "default-collector",
			TargetAllocatorImage: "default-ta-allocator",
		}
		params := manifests.Params{
			Log:     logr.Discard(),
			Config:  cfg,
			OtelCol: collector,
		}
		_, err := collectorManifests.Build(params)
		if err != nil {
			warnings = append(warnings, err.Error())
			return warnings
		}
		return nil
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := config.Config{
				CollectorImage:       "collector:v0.0.0",
				TargetAllocatorImage: "ta:v0.0.0",
			}
			cvw := webhook.NewCollectorWebhook(
				logr.Discard(),
				testScheme,
				cfg,
				getReviewer(test.shouldFailSar),
				nil,
				nil,
				bv,
				nil,
			)
			ctx := context.Background()
			err := cvw.Default(ctx, &test.otelcol)
			if test.expected.Spec.Config.Service.Telemetry == nil {
				_, applyErr := otelconfig.ServiceApplyDefaults(&test.expected.Spec.Config.Service, logr.Discard())
				assert.NoError(t, applyErr, "could not apply defaults")
			}
			assert.NoError(t, err)
			if diff := cmp.Diff(test.expected, test.otelcol); diff != "" {
				t.Errorf("v1beta1.OpenTelemetryCollector mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCollectorDefaultingWebhook_DryRun(t *testing.T) {
	dryRunTrue := true
	dryRunFalse := false

	tests := []struct {
		name         string
		dryRun       *bool
		expectEvents bool
	}{
		{
			name:         "no admission request context records events",
			dryRun:       nil,
			expectEvents: true,
		},
		{
			name:         "dryRun=false records events",
			dryRun:       &dryRunFalse,
			expectEvents: true,
		},
		{
			name:         "dryRun=true does not record events",
			dryRun:       &dryRunTrue,
			expectEvents: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := events.NewFakeRecorder(10)
			cvw := webhook.NewCollectorWebhook(
				logr.Discard(),
				testScheme,
				config.Config{},
				nil,
				recorder,
				nil,
				nil,
				nil,
			)

			ctx := context.Background()
			if tt.dryRun != nil {
				ctx = admission.NewContextWithRequest(ctx, admission.Request{
					AdmissionRequest: admissionv1.AdmissionRequest{
						DryRun: tt.dryRun,
					},
				})
			}

			col := v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: v1beta1.Config{
						Receivers: v1beta1.AnyConfig{
							Object: map[string]any{
								"otlp": map[string]any{},
							},
						},
						Exporters: v1beta1.AnyConfig{
							Object: map[string]any{
								"debug": map[string]any{},
							},
						},
						Service: v1beta1.Service{
							Pipelines: map[string]*v1beta1.Pipeline{
								"traces": {
									Receivers: []string{"otlp"},
									Exporters: []string{"debug"},
								},
							},
						},
					},
				},
			}

			err := cvw.Default(ctx, &col)
			require.NoError(t, err)

			if tt.expectEvents {
				select {
				case <-recorder.Events:
				default:
					t.Fatal("expected events to be recorded, but none were")
				}
			} else {
				select {
				case event := <-recorder.Events:
					t.Fatalf("expected no events for dry-run, but got: %s", event)
				default:
				}
			}
		})
	}
}

var cfgYaml = `receivers:
 examplereceiver:
   endpoint: "0.0.0.0:12345"
 examplereceiver/settings:
   endpoint: "0.0.0.0:12346"
 prometheus:
   config:
     scrape_configs:
       - job_name: otel-collector
         scrape_interval: 10s
 jaeger/custom:
   protocols:
     thrift_http:
       endpoint: 0.0.0.0:15268
`

func TestOTELColValidatingWebhook(t *testing.T) {
	minusOne := int32(-1)
	zero := int32(0)
	one := int32(1)
	three := int32(3)
	five := int32(5)
	maxInt := int32(math.MaxInt32)

	cfg := v1beta1.Config{
		Service: v1beta1.Service{
			Telemetry: &v1beta1.AnyConfig{
				Object: map[string]any{
					"metrics": map[string]any{
						"readers": []map[string]any{
							{
								"pull": map[string]any{
									"exporter": map[string]any{
										"prometheus": map[string]any{
											"host": "${env:POD_ID}",
											"port": int32(8888),
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	err := go_yaml.Unmarshal([]byte(cfgYaml), &cfg)
	require.NoError(t, err)

	tests := []struct {
		name             string
		otelcol          v1beta1.OpenTelemetryCollector
		expectedErr      string
		expectedWarnings []string
		shouldFailSar    bool
	}{
		{
			name:    "valid empty spec",
			otelcol: v1beta1.OpenTelemetryCollector{},
		},
		{
			name: "valid full spec",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas: &three,
						Ports: []v1beta1.PortsSpec{
							{
								ServicePort: v1.ServicePort{
									Name: "port1",
									Port: 5555,
								},
							},
							{
								ServicePort: v1.ServicePort{
									Name:     "port2",
									Port:     5554,
									Protocol: v1.ProtocolUDP,
								},
							},
						},
					},
					Autoscaler: &v1beta1.AutoscalerSpec{
						MinReplicas: &one,
						MaxReplicas: &five,
						Behavior: &autoscalingv2.HorizontalPodAutoscalerBehavior{
							ScaleDown: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &three,
							},
							ScaleUp: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &five,
							},
						},
						TargetCPUUtilization: &five,
					},
					UpgradeStrategy: "adhoc",
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: true,
					},
					Config: cfg,
				},
			},
		},
		{
			name: "valid spec with command override",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas: &one,
					},
					UpgradeStrategy: "adhoc",
					Command:         []string{"/usr/share/agent", "otel"},
					Config:          cfg,
				},
			},
		},
		{
			name:          "prom CR admissions warning",
			shouldFailSar: true, // force failure
			otelcol: v1beta1.OpenTelemetryCollector{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "adm-warning",
					Namespace: "test-ns",
				},
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas: &three,
						Ports: []v1beta1.PortsSpec{
							{
								ServicePort: v1.ServicePort{
									Name: "port1",
									Port: 5555,
								},
							},
							{
								ServicePort: v1.ServicePort{
									Name:     "port2",
									Port:     5554,
									Protocol: v1.ProtocolUDP,
								},
							},
						},
					},
					Autoscaler: &v1beta1.AutoscalerSpec{
						MinReplicas: &one,
						MaxReplicas: &five,
						Behavior: &autoscalingv2.HorizontalPodAutoscalerBehavior{
							ScaleDown: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &three,
							},
							ScaleUp: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &five,
							},
						},
						TargetCPUUtilization: &five,
					},
					UpgradeStrategy: "adhoc",
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:      true,
						PrometheusCR: v1beta1.TargetAllocatorPrometheusCR{Enabled: true},
					},
					Config: cfg,
				},
			},
			expectedWarnings: []string{
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - monitoring.coreos.com/servicemonitors: [*]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - monitoring.coreos.com/podmonitors: [*]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - nodes/metrics: [get,list,watch]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - services: [get,list,watch]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - endpoints: [get,list,watch]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - namespaces: [get,list,watch]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - networking.k8s.io/ingresses: [get,list,watch]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - nodes: [get,list,watch]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - pods: [get,list,watch]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - configmaps: [get]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - discovery.k8s.io/endpointslices: [get,list,watch]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - nonResourceURL: /metrics: [get]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - nonResourceURL: /api: [get]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - nonResourceURL: /api/*: [get]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - nonResourceURL: /apis: [get]",
				"missing the following rules for system:serviceaccount:test-ns:adm-warning-targetallocator - nonResourceURL: /apis/*: [get]",
			},
		},
		{
			name:          "prom CR no admissions warning",
			shouldFailSar: false, // force SAR okay
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode:            v1beta1.ModeStatefulSet,
					UpgradeStrategy: "adhoc",
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas: &three,
						Ports: []v1beta1.PortsSpec{
							{
								ServicePort: v1.ServicePort{
									Name: "port1",
									Port: 5555,
								},
							},
							{
								ServicePort: v1.ServicePort{
									Name:     "port2",
									Port:     5554,
									Protocol: v1.ProtocolUDP,
								},
							},
						},
					},
					Autoscaler: &v1beta1.AutoscalerSpec{
						Behavior: &autoscalingv2.HorizontalPodAutoscalerBehavior{
							ScaleDown: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &three,
							},
							ScaleUp: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &five,
							},
						},
						TargetCPUUtilization: &five,
					},
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:      true,
						PrometheusCR: v1beta1.TargetAllocatorPrometheusCR{Enabled: true},
					},
					Config: cfg,
				},
			},
		},
		{
			name: "invalid mode with volume claim templates",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeSidecar,
					StatefulSetCommonFields: v1beta1.StatefulSetCommonFields{
						VolumeClaimTemplates: []v1.PersistentVolumeClaim{{}, {}},
					},
				},
			},
			expectedErr: "does not support the attribute 'volumeClaimTemplates'",
		},
		{
			name: "invalid mode with persistentVolumeClaimRetentionPolicy",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeSidecar,
					StatefulSetCommonFields: v1beta1.StatefulSetCommonFields{
						PersistentVolumeClaimRetentionPolicy: &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
							WhenDeleted: appsv1.RetainPersistentVolumeClaimRetentionPolicyType,
							WhenScaled:  appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
						},
					},
				},
			},
			expectedErr: "does not support the attribute 'persistentVolumeClaimRetentionPolicy'",
		},
		{
			name: "invalid mode with tolerations",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeSidecar,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Tolerations: []v1.Toleration{{}, {}},
					},
				},
			},
			expectedErr: "does not support the attribute 'tolerations'",
		},
		{
			name: "invalid mode with target allocator",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: true,
					},
				},
			},
			expectedErr: "does not support the target allocation deployment",
		},
		{
			name: "invalid target allocator config",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: true,
					},
				},
			},
			expectedErr: "the OpenTelemetry Spec Prometheus configuration is incorrect",
		},
		{
			name: "target allocator receiver set by prometheusReceiverID is missing",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					Config: v1beta1.Config{
						Receivers: v1beta1.AnyConfig{Object: map[string]any{
							"prometheus": map[string]any{
								"config": map[string]any{"scrape_configs": []any{}},
							},
						}},
					},
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:              true,
						PrometheusReceiverID: "prometheus/ta",
					},
				},
			},
			expectedErr: "no prometheus/ta available as part of the configuration",
		},
		{
			name: "invalid target allocation strategy",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDaemonSet,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:            true,
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyLeastWeighted,
					},
				},
			},
			expectedErr: "mode is set to daemonset, which must be used with target allocation strategy per-node",
		},
		{
			name: "invalid port name",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Ports: []v1beta1.PortsSpec{
							{
								ServicePort: v1.ServicePort{
									// this port name contains a non-alphanumeric character, which is invalid.
									Name:     "-test🦄port",
									Port:     12345,
									Protocol: v1.ProtocolTCP,
								},
							},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry Spec Ports configuration is incorrect",
		},
		{
			name: "invalid port name, too long",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Ports: []v1beta1.PortsSpec{
							{
								ServicePort: v1.ServicePort{
									Name: "aaaabbbbccccdddd", // len: 16, too long
									Port: 5555,
								},
							},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry Spec Ports configuration is incorrect",
		},
		{
			name: "invalid port num",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Ports: []v1beta1.PortsSpec{
							{
								ServicePort: v1.ServicePort{
									Name: "aaaabbbbccccddd", // len: 15
									// no port set means it's 0, which is invalid
								},
							},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry Spec Ports configuration is incorrect",
		},
		{
			name: "invalid max replicas",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &zero,
					},
				},
			},
		},
		{
			name: "it should return error when minReplica is set but maxReplica is not set",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MinReplicas: &three,
					},
				},
			},
			expectedErr: "spec.maxReplica must be set when spec.minReplica is set",
		},
		{
			name: "invalid replicas, greater than max",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas: &five,
					},
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
					},
				},
			},
			expectedErr: "replicas must not be greater than maxReplicas",
		},
		{
			name: "invalid min replicas, greater than max",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
						MinReplicas: &five,
					},
				},
			},
			expectedErr: "minReplicas must not be greater than maxReplicas",
		},
		{
			name: "invalid min replicas, lesser than 1",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
						MinReplicas: &zero,
					},
				},
			},
		},
		{
			name: "invalid autoscaler scale down stablization window - <0",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
						Behavior: &autoscalingv2.HorizontalPodAutoscalerBehavior{
							ScaleDown: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &minusOne,
							},
						},
					},
				},
			},
			expectedErr: "scaleDown.stabilizationWindowSeconds should be >=0 and <=3600",
		},
		{
			name: "invalid autoscaler scale down stablization window - >3600",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
						Behavior: &autoscalingv2.HorizontalPodAutoscalerBehavior{
							ScaleDown: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &maxInt,
							},
						},
					},
				},
			},
			expectedErr: "scaleDown.stabilizationWindowSeconds should be >=0 and <=3600",
		},
		{
			name: "invalid autoscaler scale up stablization window - <0",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
						Behavior: &autoscalingv2.HorizontalPodAutoscalerBehavior{
							ScaleUp: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &minusOne,
							},
						},
					},
				},
			},
			expectedErr: "scaleUp.stabilizationWindowSeconds should be >=0 and <=3600",
		},
		{
			name: "invalid autoscaler scale up stablization window - >3600",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
						Behavior: &autoscalingv2.HorizontalPodAutoscalerBehavior{
							ScaleUp: &autoscalingv2.HPAScalingRules{
								StabilizationWindowSeconds: &maxInt,
							},
						},
					},
				},
			},
			expectedErr: "scaleUp.stabilizationWindowSeconds should be >=0 and <=3600",
		},
		{
			name: "invalid autoscaler target cpu utilization",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas:          &three,
						TargetCPUUtilization: &zero,
					},
				},
			},
		},
		{
			name: "invalid autoscaler target memory utilization",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas:             &three,
						TargetMemoryUtilization: &zero,
					},
				},
			},
		},
		{
			name: "autoscaler minReplicas is less than maxReplicas",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &one,
						MinReplicas: &five,
					},
				},
			},
			expectedErr: "the OpenTelemetry Spec autoscale configuration is incorrect, minReplicas must not be greater than maxReplicas",
		},
		{
			name: "invalid autoscaler metric type",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
						Metrics: []v1beta1.MetricSpec{
							{
								Type: autoscalingv2.ResourceMetricSourceType,
							},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry Spec autoscale configuration is incorrect, metric type unsupported. Expected metric of source type Pod",
		},
		{
			name: "invalid pod metric average value",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
						Metrics: []v1beta1.MetricSpec{
							{
								Type: autoscalingv2.PodsMetricSourceType,
								Pods: &autoscalingv2.PodsMetricSource{
									Metric: autoscalingv2.MetricIdentifier{
										Name: "custom1",
									},
									Target: autoscalingv2.MetricTarget{
										Type:         autoscalingv2.AverageValueMetricType,
										AverageValue: resource.NewQuantity(int64(0), resource.DecimalSI),
									},
								},
							},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry Spec autoscale configuration is incorrect, average value should be greater than 0",
		},
		{
			name: "utilization target is not valid with pod metrics",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Autoscaler: &v1beta1.AutoscalerSpec{
						MaxReplicas: &three,
						Metrics: []v1beta1.MetricSpec{
							{
								Type: autoscalingv2.PodsMetricSourceType,
								Pods: &autoscalingv2.PodsMetricSource{
									Metric: autoscalingv2.MetricIdentifier{
										Name: "custom1",
									},
									Target: autoscalingv2.MetricTarget{
										Type:               autoscalingv2.UtilizationMetricType,
										AverageUtilization: &one,
									},
								},
							},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry Spec autoscale configuration is incorrect, invalid pods target type",
		},
		{
			name: "invalid deployment mode incompatible with ingress settings",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeSidecar,
					Ingress: v1beta1.Ingress{
						Type: v1beta1.IngressTypeIngress,
					},
				},
			},
			expectedErr: fmt.Sprintf("Ingress can only be used in combination with the modes: %s, %s, %s", v1beta1.ModeDeployment, v1beta1.ModeDaemonSet, v1beta1.ModeStatefulSet),
		},
		{
			name: "invalid mode with priorityClassName",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeSidecar,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						PriorityClassName: "test-class",
					},
				},
			},
			expectedErr: "does not support the attribute 'priorityClassName'",
		},
		{
			name: "invalid mode with affinity",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeSidecar,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Affinity: &v1.Affinity{
							NodeAffinity: &v1.NodeAffinity{
								RequiredDuringSchedulingIgnoredDuringExecution: &v1.NodeSelector{
									NodeSelectorTerms: []v1.NodeSelectorTerm{
										{
											MatchExpressions: []v1.NodeSelectorRequirement{
												{
													Key:      "node",
													Operator: v1.NodeSelectorOpIn,
													Values:   []string{"test-node"},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
			expectedErr: "does not support the attribute 'affinity'",
		},
		{
			name: "invalid AdditionalContainers",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeSidecar,
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						AdditionalContainers: []v1.Container{
							{
								Name: "test",
							},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry Collector mode is set to sidecar, which does not support the attribute 'AdditionalContainers'",
		},
		{
			name: "missing ingress hostname for subdomain ruleType",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Ingress: v1beta1.Ingress{
						RuleType: v1beta1.IngressRuleTypeSubdomain,
					},
				},
			},
			expectedErr: "a valid Ingress hostname has to be defined for subdomain ruleType",
		},
		{
			name: "invalid updateStrategy for Deployment mode",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeDeployment,
					DaemonSetUpdateStrategy: appsv1.DaemonSetUpdateStrategy{
						Type: "RollingUpdate",
						RollingUpdate: &appsv1.RollingUpdateDaemonSet{
							MaxSurge:       &intstr.IntOrString{Type: intstr.Int, IntVal: int32(1)},
							MaxUnavailable: &intstr.IntOrString{Type: intstr.Int, IntVal: int32(1)},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry Collector mode is set to deployment, which does not support the attribute 'updateStrategy'",
		},
		{
			name: "invalid updateStrategy for Statefulset mode",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					DeploymentUpdateStrategy: appsv1.DeploymentStrategy{
						Type: "RollingUpdate",
						RollingUpdate: &appsv1.RollingUpdateDeployment{
							MaxSurge:       &intstr.IntOrString{Type: intstr.Int, IntVal: int32(1)},
							MaxUnavailable: &intstr.IntOrString{Type: intstr.Int, IntVal: int32(1)},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry Collector mode is set to statefulset, which does not support the attribute 'deploymentUpdateStrategy'",
		},
		{
			name: "missing port for ingress type",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Ports: []v1beta1.PortsSpec{
							{
								ServicePort: v1.ServicePort{},
							},
						},
					},
					Ingress: v1beta1.Ingress{
						Type: v1beta1.IngressTypeIngress,
					},
				},
			},
			expectedErr: "the OpenTelemetry Spec Ports configuration is incorrect",
		},
		{
			name: "invalid port number in config - too large",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: v1beta1.Config{
						Receivers: v1beta1.AnyConfig{
							Object: map[string]any{
								"otlp": map[string]any{
									"protocols": map[string]any{
										"grpc": map[string]any{
											"endpoint": "0.0.0.0:65536",
										},
									},
								},
							},
						},
						Exporters: v1beta1.AnyConfig{
							Object: map[string]any{
								"debug": map[string]any{},
							},
						},
						Service: v1beta1.Service{
							Pipelines: map[string]*v1beta1.Pipeline{
								"traces": {
									Receivers: []string{"otlp"},
									Exporters: []string{"debug"},
								},
							},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry config is incorrect. The port",
		},
		{
			name: "port validation - zero port currently not validated",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: v1beta1.Config{
						Receivers: v1beta1.AnyConfig{
							Object: map[string]any{
								"otlp": map[string]any{
									"protocols": map[string]any{
										"grpc": map[string]any{
											"endpoint": "0.0.0.0:0",
										},
									},
								},
							},
						},
						Exporters: v1beta1.AnyConfig{
							Object: map[string]any{
								"debug": map[string]any{},
							},
						},
						Service: v1beta1.Service{
							Pipelines: map[string]*v1beta1.Pipeline{
								"traces": {
									Receivers: []string{"otlp"},
									Exporters: []string{"debug"},
								},
							},
						},
					},
				},
			},
			// TODO: This should fail validation when port validation is fully implemented
		},
		{
			name: "port validation - negative port currently not validated",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: v1beta1.Config{
						Receivers: v1beta1.AnyConfig{
							Object: map[string]any{
								"otlp": map[string]any{
									"protocols": map[string]any{
										"grpc": map[string]any{
											"endpoint": "0.0.0.0:-1",
										},
									},
								},
							},
						},
						Exporters: v1beta1.AnyConfig{
							Object: map[string]any{
								"debug": map[string]any{},
							},
						},
						Service: v1beta1.Service{
							Pipelines: map[string]*v1beta1.Pipeline{
								"traces": {
									Receivers: []string{"otlp"},
									Exporters: []string{"debug"},
								},
							},
						},
					},
				},
			},
			// TODO: This should fail validation when port validation is fully implemented
		},
		{
			name: "invalid port number in zipkin receiver config - too large",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: v1beta1.Config{
						Receivers: v1beta1.AnyConfig{
							Object: map[string]any{
								"zipkin": map[string]any{
									"endpoint": "0.0.0.0:65537",
								},
							},
						},
						Exporters: v1beta1.AnyConfig{
							Object: map[string]any{
								"debug": map[string]any{},
							},
						},
						Service: v1beta1.Service{
							Pipelines: map[string]*v1beta1.Pipeline{
								"traces": {
									Receivers: []string{"zipkin"},
									Exporters: []string{"debug"},
								},
							},
						},
					},
				},
			},
			expectedErr: "the OpenTelemetry config is incorrect. The port",
		},
	}

	bv := func(_ context.Context, collector v1beta1.OpenTelemetryCollector) admission.Warnings {
		var warnings admission.Warnings
		cfg := config.Config{
			TargetAllocatorAvailability: targetallocator.Available,
			CollectorImage:              "default-collector",
			TargetAllocatorImage:        "default-ta-allocator",
		}
		params := manifests.Params{
			Log:     logr.Discard(),
			Config:  cfg,
			OtelCol: collector,
		}
		_, err := collectorManifests.Build(params)
		if err != nil {
			warnings = append(warnings, err.Error())
			return warnings
		}
		return nil
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := config.Config{
				TargetAllocatorAvailability: targetallocator.Available,
				CollectorImage:              "default-collector",
				TargetAllocatorImage:        "default-ta-allocator",
			}
			cvw := webhook.NewCollectorWebhook(
				logr.Discard(),
				testScheme,
				cfg,
				getReviewer(test.shouldFailSar),
				nil,
				nil,
				bv,
				nil,
			)
			ctx := context.Background()
			warnings, err := cvw.ValidateCreate(ctx, &test.otelcol)
			if test.expectedErr == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, test.expectedErr)
			}
			assert.Equal(t, len(test.expectedWarnings), len(warnings))
			assert.ElementsMatch(t, warnings, test.expectedWarnings)
		})
	}
}

func TestCollectorMTLSAvailabilityChanges(t *testing.T) {
	var current atomic.Int64
	cfg := config.New()
	cfg.TargetAllocatorAvailability = targetallocator.Available
	cfg.Internal.CertManagerAvailability = func() certmanager.Availability { return certmanager.Availability(current.Load()) }
	col := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Mode: v1beta1.ModeStatefulSet,
			TargetAllocator: v1beta1.TargetAllocatorEmbedded{
				Enabled: true,
				Mtls:    &v1beta1.TargetAllocatorMTLS{Enabled: true},
			},
		},
	}
	require.NoError(t, go_yaml.Unmarshal([]byte(cfgYaml), &col.Spec.Config))
	w := webhook.NewCollectorWebhook(logr.Discard(), testScheme, cfg, getReviewer(false), nil, nil, nil, nil)
	for _, availability := range []certmanager.Availability{certmanager.NotAvailable, certmanager.Available, certmanager.NotAvailable} {
		current.Store(int64(availability))
		_, err := w.ValidateCreate(t.Context(), &col)
		if availability == certmanager.Available {
			require.NoError(t, err)
		} else {
			require.ErrorContains(t, err, "cert-manager is not available")
		}
	}
}

func TestCollectorMTLSValidation(t *testing.T) {
	cfg := v1beta1.Config{}
	err := go_yaml.Unmarshal([]byte(cfgYaml), &cfg)
	require.NoError(t, err)

	tests := []struct {
		name                 string
		otelcol              v1beta1.OpenTelemetryCollector
		certManagerAvailable bool
		expectedErr          string
	}{
		{
			name: "mTLS with useCertManager true and cert-manager not available",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: true,
						Mtls:    &v1beta1.TargetAllocatorMTLS{Enabled: true, UseCertManager: new(true)},
					},
					Config: cfg,
				},
			},
			expectedErr: "mTLS is enabled with useCertManager but cert-manager is not available",
		},
		{
			name: "mTLS with useCertManager defaulted and cert-manager not available",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: true,
						Mtls:    &v1beta1.TargetAllocatorMTLS{Enabled: true},
					},
					Config: cfg,
				},
			},
			expectedErr: "mTLS is enabled with useCertManager but cert-manager is not available",
		},
		{
			name: "mTLS with useCertManager false and user-provided certificates",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: true,
						Mtls: &v1beta1.TargetAllocatorMTLS{
							Enabled:        true,
							UseCertManager: new(false),
							TLS: &v1beta1.TargetAllocatorTLS{
								CertificateAuthorityCertificate: &v1beta1.CAReference{Secret: &v1beta1.SecretKeySelector{Name: "ca-secret"}},
								ServerCertificate: &v1beta1.CertificateReference{
									CertificateSecret: v1beta1.SecretKeySelector{Name: "server-secret"},
									KeySecret:         v1beta1.SecretKeySelector{Name: "server-secret"},
								},
								ClientCertificate: &v1beta1.CertificateReference{
									CertificateSecret: v1beta1.SecretKeySelector{Name: "client-secret"},
									KeySecret:         v1beta1.SecretKeySelector{Name: "client-secret"},
								},
							},
						},
					},
					Config: cfg,
				},
			},
		},
		{
			name: "mTLS with useCertManager false but missing certificate secrets",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: true,
						Mtls:    &v1beta1.TargetAllocatorMTLS{Enabled: true, UseCertManager: new(false)},
					},
					Config: cfg,
				},
			},
			expectedErr: "tls.serverCertificate and tls.clientCertificate must both be set",
		},
		{
			name: "mTLS with useCertManager true and cert-manager available",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Mode: v1beta1.ModeStatefulSet,
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled:      true,
						Mtls:         &v1beta1.TargetAllocatorMTLS{Enabled: true, UseCertManager: new(true)},
						PrometheusCR: v1beta1.TargetAllocatorPrometheusCR{Enabled: true},
					},
					Config: cfg,
				},
			},
			certManagerAvailable: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cmAvailability := certmanager.NotAvailable
			if test.certManagerAvailable {
				cmAvailability = certmanager.Available
			}
			cfg := config.Config{
				TargetAllocatorAvailability: targetallocator.Available,
				CollectorImage:              "default-collector",
				TargetAllocatorImage:        "default-ta-allocator",
				CertManagerAvailability:     cmAvailability,
			}
			cvw := webhook.NewCollectorWebhook(
				logr.Discard(),
				testScheme,
				cfg,
				getReviewer(false),
				nil,
				nil,
				nil,
				nil,
			)
			ctx := context.Background()
			_, err := cvw.Validate(ctx, &test.otelcol)
			if test.expectedErr == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, test.expectedErr)
			}
		})
	}
}

func TestOTELColValidateUpdateWebhook(t *testing.T) {
	tests := []struct {
		name             string
		otelcolOld       v1beta1.OpenTelemetryCollector
		otelcolNew       v1beta1.OpenTelemetryCollector
		expectedErr      string
		expectedWarnings []string
		shouldFailSar    bool
	}{
		{
			name: "mode should not be changed",
			otelcolOld: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{Mode: v1beta1.ModeStatefulSet},
			},
			otelcolNew: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{Mode: v1beta1.ModeDeployment},
			},
			expectedErr: "which does not support modification",
		},
	}

	bv := func(_ context.Context, collector v1beta1.OpenTelemetryCollector) admission.Warnings {
		var warnings admission.Warnings
		cfg := config.Config{
			CollectorImage:       "default-collector",
			TargetAllocatorImage: "default-ta-allocator",
		}
		params := manifests.Params{
			Log:     logr.Discard(),
			Config:  cfg,
			OtelCol: collector,
		}
		_, err := collectorManifests.Build(params)
		if err != nil {
			warnings = append(warnings, err.Error())
			return warnings
		}
		return nil
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := config.Config{
				CollectorImage:       "collector:v0.0.0",
				TargetAllocatorImage: "ta:v0.0.0",
			}
			cvw := webhook.NewCollectorWebhook(
				logr.Discard(),
				testScheme,
				cfg,
				getReviewer(test.shouldFailSar),
				nil,
				nil,
				bv,
				nil,
			)
			ctx := context.Background()
			warnings, err := cvw.ValidateUpdate(ctx, &test.otelcolOld, &test.otelcolNew)
			if test.expectedErr == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, test.expectedErr)
			}
			assert.Equal(t, len(test.expectedWarnings), len(warnings))
			assert.ElementsMatch(t, warnings, test.expectedWarnings)
		})
	}
}

func TestValidationViaCRDAnnotations(t *testing.T) {
	name := "test-collector"

	minimalCollector := func(namespace string) *v1beta1.OpenTelemetryCollector {
		return &v1beta1.OpenTelemetryCollector{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
			},
			Spec: v1beta1.OpenTelemetryCollectorSpec{
				Mode:            v1beta1.ModeDeployment,
				UpgradeStrategy: v1beta1.UpgradeStrategyAutomatic,
				Config: v1beta1.Config{
					Receivers: v1beta1.AnyConfig{
						Object: map[string]any{
							"otlp": map[string]any{},
						},
					},
					Exporters: v1beta1.AnyConfig{
						Object: map[string]any{
							"debug": map[string]any{},
						},
					},
					Service: v1beta1.Service{
						Pipelines: map[string]*v1beta1.Pipeline{
							"traces": {
								Receivers: []string{"otlp"},
								Exporters: []string{"debug"},
							},
						},
					},
				},
			},
		}
	}

	cases := []struct {
		name        string
		collector   func(namespace string) *v1beta1.OpenTelemetryCollector
		expectedErr string
	}{
		{
			name: "Minimal collector",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				return minimalCollector(namespace)
			},
		},
		{
			name: "Valid LivenessProve",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.LivenessProbe = &v1beta1.Probe{
					InitialDelaySeconds:           new(int32(0)),
					TimeoutSeconds:                new(int32(1)),
					PeriodSeconds:                 new(int32(1)),
					SuccessThreshold:              new(int32(1)),
					FailureThreshold:              new(int32(1)),
					TerminationGracePeriodSeconds: new(int64(1)),
				}
				return c
			},
		},
		{
			name: "LivenessProve initialDelaySeconds below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.LivenessProbe = &v1beta1.Probe{
					InitialDelaySeconds: new(int32(-1)),
				}
				return c
			},
			expectedErr: "spec.livenessProbe.initialDelaySeconds in body should be greater than or equal to 0",
		},
		{
			name: "LivenessProbe timeoutSeconds below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.LivenessProbe = &v1beta1.Probe{
					TimeoutSeconds: new(int32(0)),
				}
				return c
			},
			expectedErr: "spec.livenessProbe.timeoutSeconds in body should be greater than or equal to 1",
		},
		{
			name: "LivenessProbe periodSeconds below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.LivenessProbe = &v1beta1.Probe{
					PeriodSeconds: new(int32(0)),
				}
				return c
			},
			expectedErr: "spec.livenessProbe.periodSeconds in body should be greater than or equal to 1",
		},
		{
			name: "LivenessProbe successThreshold below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.LivenessProbe = &v1beta1.Probe{
					SuccessThreshold: new(int32(0)),
				}
				return c
			},
			expectedErr: "spec.livenessProbe.successThreshold in body should be greater than or equal to 1",
		},
		{
			name: "LivenessProbe failureThreshold below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.LivenessProbe = &v1beta1.Probe{
					FailureThreshold: new(int32(0)),
				}
				return c
			},
			expectedErr: "spec.livenessProbe.failureThreshold in body should be greater than or equal to 1",
		},
		{
			name: "LivenessProbe terminationGracePeriodSeconds below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.LivenessProbe = &v1beta1.Probe{
					TerminationGracePeriodSeconds: new(int64(0)),
				}
				return c
			},
			expectedErr: "spec.livenessProbe.terminationGracePeriodSeconds in body should be greater than or equal to 1",
		},
		{
			name: "Valid Autoscaler",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.Autoscaler = &v1beta1.AutoscalerSpec{
					MinReplicas:             new(int32(1)),
					MaxReplicas:             new(int32(3)),
					TargetCPUUtilization:    new(int32(80)),
					TargetMemoryUtilization: new(int32(75)),
				}
				return c
			},
		},
		{
			name: "Autoscaler maxReplicas below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.Autoscaler = &v1beta1.AutoscalerSpec{
					MaxReplicas: new(int32(0)),
				}
				return c
			},
			expectedErr: "spec.autoscaler.maxReplicas in body should be greater than or equal to 1",
		},
		{
			name: "Autoscaler minReplicas below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.Autoscaler = &v1beta1.AutoscalerSpec{
					MinReplicas: new(int32(0)),
					MaxReplicas: new(int32(1)),
				}
				return c
			},
			expectedErr: "spec.autoscaler.minReplicas in body should be greater than or equal to 1",
		},
		{
			name: "Autoscaler targetCPUUtilization below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.Autoscaler = &v1beta1.AutoscalerSpec{
					MaxReplicas:          new(int32(1)),
					TargetCPUUtilization: new(int32(0)),
				}
				return c
			},
			expectedErr: "spec.autoscaler.targetCPUUtilization in body should be greater than or equal to 1",
		},
		{
			name: "Autoscaler targetMemoryUtilization below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.Autoscaler = &v1beta1.AutoscalerSpec{
					MaxReplicas:             new(int32(1)),
					TargetMemoryUtilization: new(int32(0)),
				}
				return c
			},
			expectedErr: "spec.autoscaler.targetMemoryUtilization in body should be greater than or equal to 1",
		},
		{
			name: "Valid Ports hostPort",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.Ports = []v1beta1.PortsSpec{
					{
						HostPort: 1025,
						ServicePort: v1.ServicePort{
							Name: "otlp",
							Port: 4317,
						},
					},
				}
				return c
			},
		},
		{
			name: "Ports hostPort below minimum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.Ports = []v1beta1.PortsSpec{
					{
						HostPort: -1,
						ServicePort: v1.ServicePort{
							Name: "otlp",
							Port: 4317,
						},
					},
				}
				return c
			},
			expectedErr: "spec.ports[0].hostPort in body should be greater than or equal to 0",
		},
		{
			name: "Ports hostPort above maximum",
			collector: func(namespace string) *v1beta1.OpenTelemetryCollector {
				c := minimalCollector(namespace)
				c.Spec.Ports = []v1beta1.PortsSpec{
					{
						HostPort: 65536,
						ServicePort: v1.ServicePort{
							Name: "otlp",
							Port: 4317,
						},
					},
				}
				return c
			},
			expectedErr: "spec.ports[0].hostPort in body should be less than or equal to 65535",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			ns := prepareNamespace(t, ctx)

			err := k8sClient.Create(ctx, tc.collector(ns))
			if tc.expectedErr != "" {
				require.Error(t, err)
				require.ErrorContains(t, err, tc.expectedErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func getReviewer(shouldFailSAR bool) *rbac.Reviewer {
	c := fake.NewClientset()
	c.PrependReactor("create", "subjectaccessreviews", func(action kubeTesting.Action) (handled bool, ret runtime.Object, err error) {
		// check our expectation here
		if !action.Matches("create", "subjectaccessreviews") {
			return false, nil, errors.New("must be a create for a SAR")
		}
		sar, ok := action.(kubeTesting.CreateAction).GetObject().DeepCopyObject().(*authv1.SubjectAccessReview)
		if !ok || sar == nil {
			return false, nil, errors.New("bad object")
		}
		sar.Status = authv1.SubjectAccessReviewStatus{
			Allowed: !shouldFailSAR,
			Denied:  shouldFailSAR,
		}
		return true, sar, nil
	})
	return rbac.NewReviewer(c)
}

// getReviewerDelta returns a Reviewer whose fake client responds differently to SA SARs
// (identifiable by a "system:serviceaccount:" user prefix) vs user SARs. This is used
// to test the delta logic in validateRBACPrivilegeEscalation: saAllowed controls whether
// the SA is considered to already hold the permissions, and userAllowed controls whether
// the requesting user holds those permissions.
func getReviewerDelta(saAllowed, userAllowed bool) *rbac.Reviewer {
	c := fake.NewClientset()
	c.PrependReactor("create", "subjectaccessreviews", func(action kubeTesting.Action) (handled bool, ret runtime.Object, err error) {
		if !action.Matches("create", "subjectaccessreviews") {
			return false, nil, errors.New("must be a create for a SAR")
		}
		sar, ok := action.(kubeTesting.CreateAction).GetObject().DeepCopyObject().(*authv1.SubjectAccessReview)
		if !ok || sar == nil {
			return false, nil, errors.New("bad object")
		}
		isSA := strings.HasPrefix(sar.Spec.User, "system:serviceaccount:")
		allowed := userAllowed
		if isSA {
			allowed = saAllowed
		}
		sar.Status = authv1.SubjectAccessReviewStatus{
			Allowed: allowed,
			Denied:  !allowed,
		}
		return true, sar, nil
	})
	return rbac.NewReviewer(c)
}

// getReviewerRequiringOID returns a Reviewer whose fake client denies SA SARs and allows user
// SARs only when they carry the "oid" extra field, as the AKS Azure RBAC authorizer requires.
func getReviewerRequiringOID() *rbac.Reviewer {
	c := fake.NewClientset()
	c.PrependReactor("create", "subjectaccessreviews", func(action kubeTesting.Action) (handled bool, ret runtime.Object, err error) {
		sar, ok := action.(kubeTesting.CreateAction).GetObject().DeepCopyObject().(*authv1.SubjectAccessReview)
		if !ok || sar == nil {
			return false, nil, errors.New("bad object")
		}
		_, hasOID := sar.Spec.Extra["oid"]
		allowed := !strings.HasPrefix(sar.Spec.User, "system:serviceaccount:") && hasOID
		sar.Status = authv1.SubjectAccessReviewStatus{
			Allowed: allowed,
			Denied:  !allowed,
		}
		return true, sar, nil
	})
	return rbac.NewReviewer(c)
}

// requestContext injects an admission.Request carrying the given user into ctx.
func requestContext(ctx context.Context, user authenticationv1.UserInfo) context.Context {
	return admission.NewContextWithRequest(ctx, admission.Request{
		AdmissionRequest: admissionv1.AdmissionRequest{
			UserInfo: user,
		},
	})
}

// k8seventsCollector returns a minimal collector whose config contains the k8s_events
// receiver — a receiver that requires RBAC rules (get/list/watch on events).
func k8seventsCollector() v1beta1.OpenTelemetryCollector {
	const cfgYAML = `
receivers:
  k8s_events: {}
exporters:
  debug: {}
service:
  pipelines:
    logs:
      receivers: [k8s_events]
      exporters: [debug]
`
	var cfg v1beta1.Config
	if err := go_yaml.Unmarshal([]byte(cfgYAML), &cfg); err != nil {
		panic(err)
	}
	return v1beta1.OpenTelemetryCollector{
		ObjectMeta: metav1.ObjectMeta{Name: "test-col", Namespace: "default"},
		Spec:       v1beta1.OpenTelemetryCollectorSpec{Config: cfg},
	}
}

func TestValidateRBACPrivilegeEscalation(t *testing.T) {
	// A config that produces RBAC rules (k8s_events receiver requires get/list/watch on events).
	col := k8seventsCollector()

	tests := []struct {
		name             string
		createRBACPerms  autoRBAC.Availability
		reviewer         *rbac.Reviewer
		injectRequest    bool
		user             authenticationv1.UserInfo
		expectedWarnings []string
		expectedErr      string
	}{
		{
			name:            "feature disabled — no check performed",
			createRBACPerms: autoRBAC.NotAvailable,
			reviewer:        getReviewerDelta(false, false), // would deny everything but never called
			injectRequest:   true,
			user:            authenticationv1.UserInfo{Username: "alice"},
		},
		{
			name:            "no admission request in context — check skipped",
			createRBACPerms: autoRBAC.Available,
			reviewer:        getReviewerDelta(false, false), // would deny everything but never called
			injectRequest:   false,
		},
		{
			name:            "SA already holds all required permissions — allowed regardless of user",
			createRBACPerms: autoRBAC.Available,
			reviewer:        getReviewerDelta(true, false), // SA allowed, user would be denied but delta is empty
			injectRequest:   true,
			user:            authenticationv1.UserInfo{Username: "alice", Groups: []string{"platform"}},
		},
		{
			name:            "SA lacks permissions, user holds them — allowed",
			createRBACPerms: autoRBAC.Available,
			reviewer:        getReviewerDelta(false, true), // SA denied → delta = all rules; user allowed
			injectRequest:   true,
			user:            authenticationv1.UserInfo{Username: "alice", Groups: []string{"platform"}},
		},
		{
			name:            "SA lacks permissions, user also lacks them — request rejected",
			createRBACPerms: autoRBAC.Available,
			reviewer:        getReviewerDelta(false, false), // SA denied → delta = all rules; user also denied
			injectRequest:   true,
			user:            authenticationv1.UserInfo{Username: "bob", Groups: []string{"readonly"}},
			// k8s_events receiver requires get/list/watch on events (core group).
			expectedErr: `user "bob" is not allowed to create a collector whose config would grant permissions they do not hold`,
		},
		{
			name:            "SA lacks permissions, user authorized through extra fields — allowed",
			createRBACPerms: autoRBAC.Available,
			reviewer:        getReviewerRequiringOID(),
			injectRequest:   true,
			user: authenticationv1.UserInfo{
				Username: "a3674898-e302-49d1-9f8f-1b9d6c0496a3",
				Groups:   []string{"system:authenticated"},
				Extra: map[string]authenticationv1.ExtraValue{
					"oid": {"a3674898-e302-49d1-9f8f-1b9d6c0496a3"},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := config.Config{
				CollectorImage:       "default-collector",
				TargetAllocatorImage: "default-ta-allocator",
				Internal: config.Internal{
					CreateClusterRBACPermissions: tt.createRBACPerms,
				},
			}
			cvw := webhook.NewCollectorWebhook(
				logr.Discard(),
				testScheme,
				cfg,
				tt.reviewer,
				nil,
				nil,
				nil,
				nil,
			)

			ctx := context.Background()
			if tt.injectRequest {
				ctx = requestContext(ctx, tt.user)
			}

			warnings, err := cvw.ValidateCreate(ctx, col.DeepCopy())
			if tt.expectedErr != "" {
				require.ErrorContains(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.expectedWarnings, warnings)
		})
	}
}

func TestValidateAutoscalerDoesNotBypassDownstreamChecks(t *testing.T) {
	maxReplicas := int32(2)

	t.Run("rbac privilege escalation check still runs with autoscaler", func(t *testing.T) {
		col := k8seventsCollector()
		col.Spec.Autoscaler = &v1beta1.AutoscalerSpec{MaxReplicas: &maxReplicas}
		cvw := webhook.NewCollectorWebhook(
			logr.Discard(),
			testScheme,
			config.Config{
				CollectorImage:       "default-collector",
				TargetAllocatorImage: "default-ta-allocator",
				Internal: config.Internal{
					CreateClusterRBACPermissions: autoRBAC.Available,
				},
			},
			getReviewerDelta(false, false),
			nil,
			nil,
			nil,
			nil,
		)
		ctx := requestContext(context.Background(), authenticationv1.UserInfo{Username: "bob", Groups: []string{"readonly"}})

		_, err := cvw.ValidateCreate(ctx, col.DeepCopy())
		require.ErrorContains(t, err, `user "bob" is not allowed to create a collector whose config would grant permissions they do not hold`)

		_, err = cvw.ValidateUpdate(ctx, col.DeepCopy(), col.DeepCopy())
		require.ErrorContains(t, err, `user "bob" is not allowed to create a collector whose config would grant permissions they do not hold`)
	})

	t.Run("fips check still runs with autoscaler", func(t *testing.T) {
		col := k8seventsCollector()
		col.Spec.Autoscaler = &v1beta1.AutoscalerSpec{MaxReplicas: &maxReplicas}
		cvw := webhook.NewCollectorWebhook(
			logr.Discard(),
			testScheme,
			config.Config{
				CollectorImage:       "default-collector",
				TargetAllocatorImage: "default-ta-allocator",
			},
			nil,
			nil,
			nil,
			nil,
			fips.NewFipsCheck([]string{"k8s_events"}, nil, nil, nil),
		)

		_, err := cvw.ValidateCreate(context.Background(), col.DeepCopy())
		require.ErrorContains(t, err, "not FIPS compliant components")
	})

	t.Run("ingress mode validation still runs with autoscaler", func(t *testing.T) {
		col := k8seventsCollector()
		col.Spec.Mode = v1beta1.ModeSidecar
		col.Spec.Ingress.Type = v1beta1.IngressTypeIngress
		col.Spec.Autoscaler = &v1beta1.AutoscalerSpec{MaxReplicas: &maxReplicas}
		cvw := webhook.NewCollectorWebhook(
			logr.Discard(),
			testScheme,
			config.Config{
				CollectorImage:       "default-collector",
				TargetAllocatorImage: "default-ta-allocator",
			},
			nil,
			nil,
			nil,
			nil,
			nil,
		)

		_, err := cvw.ValidateCreate(context.Background(), col.DeepCopy())
		require.ErrorContains(t, err, "Ingress can only be used in combination with the modes")
	})
}

func TestValidateRejectsTargetAllocatorWithoutCRD(t *testing.T) {
	collector := func(taEnabled bool) *v1beta1.OpenTelemetryCollector {
		return &v1beta1.OpenTelemetryCollector{
			ObjectMeta: metav1.ObjectMeta{Name: "test-collector", Namespace: "default"},
			Spec: v1beta1.OpenTelemetryCollectorSpec{
				Mode:            v1beta1.ModeStatefulSet,
				TargetAllocator: v1beta1.TargetAllocatorEmbedded{Enabled: taEnabled},
				Config: v1beta1.Config{
					Receivers: v1beta1.AnyConfig{Object: map[string]any{
						"prometheus": map[string]any{
							"config": map[string]any{
								"scrape_configs": []any{map[string]any{"job_name": "example"}},
							},
						},
					}},
					Exporters: v1beta1.AnyConfig{Object: map[string]any{"debug": map[string]any{}}},
					Service: v1beta1.Service{Pipelines: map[string]*v1beta1.Pipeline{
						"metrics": {Receivers: []string{"prometheus"}, Exporters: []string{"debug"}},
					}},
				},
			},
		}
	}

	tests := []struct {
		name         string
		availability targetallocator.Availability
		taEnabled    bool
		wantErr      string
	}{
		{name: "enabled without the CRD", availability: targetallocator.NotAvailable, taEnabled: true, wantErr: "the TargetAllocator CRD is not installed"},
		{name: "enabled with the CRD", availability: targetallocator.Available, taEnabled: true},
		{name: "disabled without the CRD", availability: targetallocator.NotAvailable, taEnabled: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := config.Config{
				CollectorImage:              "collector:v0.0.0",
				TargetAllocatorImage:        "ta:v0.0.0",
				TargetAllocatorAvailability: test.availability,
			}
			cvw := webhook.NewCollectorWebhook(logr.Discard(), testScheme, cfg, getReviewer(false), nil, nil, nil, nil)
			_, err := cvw.ValidateCreate(context.Background(), collector(test.taEnabled))
			if test.wantErr == "" {
				assert.NoError(t, err)
			} else {
				assert.ErrorContains(t, err, test.wantErr)
			}
		})
	}
}
