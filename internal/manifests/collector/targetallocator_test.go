// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package collector

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
)

func TestTargetAllocator(t *testing.T) {
	objectMetadata := metav1.ObjectMeta{
		Name:      "name",
		Namespace: "namespace",
		Annotations: map[string]string{
			"annotation_key": "annotation_value",
		},
		Labels: map[string]string{
			"label_key": "label_value",
		},
	}
	expectedObjectMetadata := metav1.ObjectMeta{
		Name:      "name",
		Namespace: "namespace",
		Annotations: map[string]string{
			"annotation_key": "annotation_value",
		},
		Labels: map[string]string{
			"app.kubernetes.io/managed-by": "opentelemetry-operator",
			"label_key":                    "label_value",
		},
	}
	replicas := int32(2)
	runAsNonRoot := true
	privileged := true
	runAsUser := int64(1337)
	runasGroup := int64(1338)
	emptyFilterStrategy := v1beta1.TargetAllocatorFilterStrategy("")
	relabelConfigFilterStrategy := v1beta1.TargetAllocatorFilterStrategyRelabelConfig

	testCases := []struct {
		name    string
		input   v1beta1.OpenTelemetryCollector
		want    *v1alpha1.TargetAllocator
		wantErr error
	}{
		{
			name: "disabled",
			input: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: false,
					},
				},
			},
			want: nil,
		},
		{
			name: "metadata",
			input: v1beta1.OpenTelemetryCollector{
				ObjectMeta: objectMetadata,
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: true,
					},
				},
			},
			want: &v1alpha1.TargetAllocator{
				ObjectMeta: expectedObjectMetadata,
				Spec: v1alpha1.TargetAllocatorSpec{
					FilterStrategy: &emptyFilterStrategy,
					GlobalConfig:   v1beta1.AnyConfig{},
				},
			},
		},
		{
			name: "full",
			input: v1beta1.OpenTelemetryCollector{
				ObjectMeta: objectMetadata,
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						ImagePullSecrets: []v1.LocalObjectReference{{Name: "my-registry-secret"}},
					},
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Replicas:     &replicas,
						NodeSelector: map[string]string{"key": "value"},
						Resources: v1.ResourceRequirements{
							Limits: v1.ResourceList{
								v1.ResourceCPU:    resource.MustParse("500m"),
								v1.ResourceMemory: resource.MustParse("128Mi"),
							},
							Requests: v1.ResourceList{
								v1.ResourceCPU:    resource.MustParse("500m"),
								v1.ResourceMemory: resource.MustParse("128Mi"),
							},
						},
						AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyConsistentHashing,
						FilterStrategy:     "relabel-config",
						ServiceAccount:     "serviceAccountName",
						Image:              "custom_image",
						Enabled:            true,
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
						PrometheusCR: v1beta1.TargetAllocatorPrometheusCR{
							Enabled:        true,
							ScrapeInterval: &metav1.Duration{Duration: time.Second},
							PodMonitorSelector: &metav1.LabelSelector{
								MatchLabels: map[string]string{"podmonitorkey": "podmonitorvalue"},
							},
							ServiceMonitorSelector: &metav1.LabelSelector{
								MatchLabels: map[string]string{"servicemonitorkey": "servicemonitorkey"},
							},
						},
						PodSecurityContext: &v1.PodSecurityContext{
							RunAsNonRoot: &runAsNonRoot,
							RunAsUser:    &runAsUser,
							RunAsGroup:   &runasGroup,
						},
						SecurityContext: &v1.SecurityContext{
							RunAsUser:  &runAsUser,
							Privileged: &privileged,
						},
						TopologySpreadConstraints: []v1.TopologySpreadConstraint{
							{
								MaxSkew:           1,
								TopologyKey:       "kubernetes.io/hostname",
								WhenUnsatisfiable: "DoNotSchedule",
								LabelSelector: &metav1.LabelSelector{
									MatchLabels: map[string]string{
										"foo": "bar",
									},
								},
							},
						},
						Tolerations: []v1.Toleration{
							{
								Key:    "hii",
								Value:  "greeting",
								Effect: "NoSchedule",
							},
						},
						Env: []v1.EnvVar{
							{
								Name: "POD_NAME",
								ValueFrom: &v1.EnvVarSource{
									FieldRef: &v1.ObjectFieldSelector{
										FieldPath: "metadata.name",
									},
								},
							},
						},
						Observability: v1beta1.ObservabilitySpec{
							Metrics: v1beta1.MetricsConfigSpec{
								EnableMetrics: true,
							},
						},
						AllowInsecureAuthSecrets: true,
						PodDisruptionBudget: &v1beta1.PodDisruptionBudgetSpec{
							MaxUnavailable: &intstr.IntOrString{
								Type:   intstr.Int,
								IntVal: 1,
							},
						},
					},
				},
			},
			want: &v1alpha1.TargetAllocator{
				ObjectMeta: expectedObjectMetadata,
				Spec: v1alpha1.TargetAllocatorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Replicas:     &replicas,
						NodeSelector: map[string]string{"key": "value"},
						Resources: v1.ResourceRequirements{
							Limits: v1.ResourceList{
								v1.ResourceCPU:    resource.MustParse("500m"),
								v1.ResourceMemory: resource.MustParse("128Mi"),
							},
							Requests: v1.ResourceList{
								v1.ResourceCPU:    resource.MustParse("500m"),
								v1.ResourceMemory: resource.MustParse("128Mi"),
							},
						},
						ServiceAccount:   "serviceAccountName",
						Image:            "custom_image",
						ImagePullSecrets: []v1.LocalObjectReference{{Name: "my-registry-secret"}},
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
						PodSecurityContext: &v1.PodSecurityContext{
							RunAsNonRoot: &runAsNonRoot,
							RunAsUser:    &runAsUser,
							RunAsGroup:   &runasGroup,
						},
						SecurityContext: &v1.SecurityContext{
							RunAsUser:  &runAsUser,
							Privileged: &privileged,
						},
						TopologySpreadConstraints: []v1.TopologySpreadConstraint{
							{
								MaxSkew:           1,
								TopologyKey:       "kubernetes.io/hostname",
								WhenUnsatisfiable: "DoNotSchedule",
								LabelSelector: &metav1.LabelSelector{
									MatchLabels: map[string]string{
										"foo": "bar",
									},
								},
							},
						},
						Tolerations: []v1.Toleration{
							{
								Key:    "hii",
								Value:  "greeting",
								Effect: "NoSchedule",
							},
						},
						Env: []v1.EnvVar{
							{
								Name: "POD_NAME",
								ValueFrom: &v1.EnvVarSource{
									FieldRef: &v1.ObjectFieldSelector{
										FieldPath: "metadata.name",
									},
								},
							},
						},

						PodDisruptionBudget: &v1beta1.PodDisruptionBudgetSpec{
							MaxUnavailable: &intstr.IntOrString{
								Type:   intstr.Int,
								IntVal: 1,
							},
						},
					},
					AllocationStrategy: v1beta1.TargetAllocatorAllocationStrategyConsistentHashing,
					FilterStrategy:     &relabelConfigFilterStrategy,
					PrometheusCR: v1beta1.TargetAllocatorPrometheusCR{
						Enabled:        true,
						ScrapeInterval: &metav1.Duration{Duration: time.Second},
						PodMonitorSelector: &metav1.LabelSelector{
							MatchLabels: map[string]string{"podmonitorkey": "podmonitorvalue"},
						},
						ServiceMonitorSelector: &metav1.LabelSelector{
							MatchLabels: map[string]string{"servicemonitorkey": "servicemonitorkey"},
						},
					},
					Observability: v1beta1.ObservabilitySpec{
						Metrics: v1beta1.MetricsConfigSpec{
							EnableMetrics: true,
						},
					},
					AllowInsecureAuthSecrets: true,
				},
			},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			params := manifests.Params{
				OtelCol: testCase.input,
			}
			actual, err := TargetAllocator(params)
			assert.Equal(t, testCase.wantErr, err)
			assert.Equal(t, testCase.want, actual)
		})
	}
}

func TestTargetAllocatorFilterAnnotations(t *testing.T) {
	params := manifests.Params{
		OtelCol: v1beta1.OpenTelemetryCollector{
			ObjectMeta: metav1.ObjectMeta{
				Name: "my-instance",
				Annotations: map[string]string{
					"foo":         "1",
					"app.foo.bar": "1",
					"kept":        "1",
				},
			},
			Spec: v1beta1.OpenTelemetryCollectorSpec{
				TargetAllocator: v1beta1.TargetAllocatorEmbedded{
					Enabled: true,
				},
			},
		},
		Config: config.Config{
			AnnotationsFilter: []string{"foo*", "app.*.bar"},
		},
	}

	actual, err := TargetAllocator(params)
	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"kept": "1"}, actual.Annotations)
}

func TestTargetAllocatorOmitsAuthorizationAnnotation(t *testing.T) {
	params := manifests.Params{
		OtelCol: v1beta1.OpenTelemetryCollector{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test",
				Namespace: "default",
				Annotations: map[string]string{
					"annotation_key":               "annotation_value",
					rbac.AuthorizedRulesAnnotation: "stamp",
				},
			},
			Spec: v1beta1.OpenTelemetryCollectorSpec{
				TargetAllocator: v1beta1.TargetAllocatorEmbedded{Enabled: true},
			},
		},
	}

	ta, err := TargetAllocator(params)
	assert.NoError(t, err)
	assert.Equal(t, map[string]string{"annotation_key": "annotation_value"}, ta.Annotations)
	assert.Equal(t, "stamp", params.OtelCol.Annotations[rbac.AuthorizedRulesAnnotation])
}

func TestTargetAllocatorPreservesExplicitFilterStrategy(t *testing.T) {
	testCases := []struct {
		name           string
		filterStrategy v1beta1.TargetAllocatorFilterStrategy
	}{
		{
			name:           "none",
			filterStrategy: v1beta1.TargetAllocatorFilterStrategyNone,
		},
		{
			name:           "legacy empty value",
			filterStrategy: "",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			targetAllocator, err := TargetAllocator(manifests.Params{
				OtelCol: v1beta1.OpenTelemetryCollector{
					Spec: v1beta1.OpenTelemetryCollectorSpec{
						TargetAllocator: v1beta1.TargetAllocatorEmbedded{
							Enabled:        true,
							FilterStrategy: testCase.filterStrategy,
						},
					},
				},
			})
			assert.NoError(t, err)
			assert.Equal(t, testCase.filterStrategy, *targetAllocator.Spec.FilterStrategy)

			encoded, err := json.Marshal(targetAllocator)
			assert.NoError(t, err)
			var object map[string]any
			assert.NoError(t, json.Unmarshal(encoded, &object))
			spec := object["spec"].(map[string]any)
			value, present := spec["filterStrategy"]
			assert.True(t, present)
			assert.Equal(t, string(testCase.filterStrategy), value)
		})
	}
}

func TestTargetAllocatorMtlsNilWhenMtlsNil(t *testing.T) {
	params := manifests.Params{
		OtelCol: v1beta1.OpenTelemetryCollector{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test",
				Namespace: "default",
			},
			Spec: v1beta1.OpenTelemetryCollectorSpec{
				TargetAllocator: v1beta1.TargetAllocatorEmbedded{
					Enabled: true,
					Mtls:    nil,
				},
			},
		},
	}

	ta, err := TargetAllocator(params)
	assert.NoError(t, err)
	assert.NotNil(t, ta)
	assert.Nil(t, ta.Spec.Mtls)
}

func TestTargetAllocatorMtlsForwardedWhenEnabled(t *testing.T) {
	params := manifests.Params{
		OtelCol: v1beta1.OpenTelemetryCollector{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test",
				Namespace: "default",
			},
			Spec: v1beta1.OpenTelemetryCollectorSpec{
				TargetAllocator: v1beta1.TargetAllocatorEmbedded{
					Enabled: true,
					Mtls:    &v1beta1.TargetAllocatorMTLS{Enabled: true},
				},
			},
		},
	}

	ta, err := TargetAllocator(params)
	assert.NoError(t, err)
	assert.NotNil(t, ta)
	assert.NotNil(t, ta.Spec.Mtls)
	assert.True(t, ta.Spec.Mtls.Enabled)
}

func TestTargetAllocatorMtlsForwardedWhenDisabled(t *testing.T) {
	params := manifests.Params{
		OtelCol: v1beta1.OpenTelemetryCollector{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test",
				Namespace: "default",
			},
			Spec: v1beta1.OpenTelemetryCollectorSpec{
				TargetAllocator: v1beta1.TargetAllocatorEmbedded{
					Enabled: true,
					Mtls:    &v1beta1.TargetAllocatorMTLS{Enabled: false},
				},
			},
		},
	}

	ta, err := TargetAllocator(params)
	assert.NoError(t, err)
	assert.NotNil(t, ta)
	assert.NotNil(t, ta.Spec.Mtls)
	assert.False(t, ta.Spec.Mtls.Enabled)
}
