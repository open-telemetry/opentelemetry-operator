// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package manifests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"

	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/manifestutils"
)

func TestMutateServiceAccount(t *testing.T) {
	existing := corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name: "simplest",
			Annotations: map[string]string{
				"config.openshift.io/serving-cert-secret-name": "my-secret",
			},
		},
	}
	desired := corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name: "simplest",
		},
	}

	mutateFn := MutateFuncFor(&existing, &desired)
	err := mutateFn()
	require.NoError(t, err)
	assert.Equal(t, corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:        "simplest",
			Annotations: map[string]string{"config.openshift.io/serving-cert-secret-name": "my-secret"},
		},
	}, existing)
}

func TestMutateService(t *testing.T) {
	preferClose := "PreferClose"
	preferSameZone := "PreferSameZone"
	trafficLocal := corev1.ServiceInternalTrafficPolicyLocal

	t.Run("copies desired spec and preserves ClusterIP", func(t *testing.T) {
		existing := corev1.Service{
			Spec: corev1.ServiceSpec{
				Ports:               []corev1.ServicePort{{Name: "otlp", Port: 4317}},
				Selector:            map[string]string{"app": "collector"},
				ClusterIP:           "10.96.0.42",
				ClusterIPs:          []string{"10.96.0.42"},
				TrafficDistribution: &preferClose,
			},
		}
		desired := corev1.Service{
			Spec: corev1.ServiceSpec{
				Ports:                 []corev1.ServicePort{{Name: "otlp", Port: 4317}, {Name: "metrics", Port: 8888}},
				Selector:              map[string]string{"app": "collector", "version": "v2"},
				InternalTrafficPolicy: &trafficLocal,
				TrafficDistribution:   &preferSameZone,
			},
		}

		mutateFn := MutateFuncFor(&existing, &desired)
		err := mutateFn()
		require.NoError(t, err)

		assert.Equal(t, desired.Spec.Ports, existing.Spec.Ports)
		assert.Equal(t, desired.Spec.Selector, existing.Spec.Selector)
		assert.Equal(t, desired.Spec.InternalTrafficPolicy, existing.Spec.InternalTrafficPolicy)
		assert.Equal(t, desired.Spec.TrafficDistribution, existing.Spec.TrafficDistribution)
		assert.Equal(t, "10.96.0.42", existing.Spec.ClusterIP)
		assert.Equal(t, []string{"10.96.0.42"}, existing.Spec.ClusterIPs)
	})
}

func TestMutateServiceIPFamilies(t *testing.T) {
	single := corev1.IPFamilyPolicySingleStack
	dual := corev1.IPFamilyPolicyRequireDualStack
	ipv6 := []corev1.IPFamily{corev1.IPv6Protocol}
	both := []corev1.IPFamily{corev1.IPv6Protocol, corev1.IPv4Protocol}

	for _, tt := range []struct {
		name         string
		families     []corev1.IPFamily
		policy       *corev1.IPFamilyPolicy
		wantFamilies []corev1.IPFamily
		wantPolicy   *corev1.IPFamilyPolicy
	}{
		{"omitted fields", nil, nil, both, &dual},
		{"omitted families", nil, &dual, both, &dual},
		{"change policy", nil, &single, both, &single},
		{"remove secondary family", ipv6, &single, ipv6, &single},
		{"validate explicit reduction", ipv6, nil, ipv6, &dual},
	} {
		t.Run(tt.name, func(t *testing.T) {
			existing := &corev1.Service{Spec: corev1.ServiceSpec{
				ClusterIP:      "fd00::1",
				ClusterIPs:     []string{"fd00::1", "10.0.0.1"},
				IPFamilies:     both,
				IPFamilyPolicy: &dual,
			}}
			desired := &corev1.Service{Spec: corev1.ServiceSpec{
				IPFamilies:     tt.families,
				IPFamilyPolicy: tt.policy,
			}}
			mutateService(existing, desired)
			assert.Equal(t, tt.wantFamilies, existing.Spec.IPFamilies)
			assert.Equal(t, tt.wantPolicy, existing.Spec.IPFamilyPolicy)
			assert.Equal(t, []string{"fd00::1", "10.0.0.1"}, existing.Spec.ClusterIPs)
		})
	}
}

func TestMutateServiceCorrectsDrift(t *testing.T) {
	existing := &corev1.Service{Spec: corev1.ServiceSpec{
		Type:                  corev1.ServiceTypeClusterIP,
		InternalTrafficPolicy: ptr.To(corev1.ServiceInternalTrafficPolicyLocal),
		SessionAffinity:       corev1.ServiceAffinityClientIP,
		Ports:                 []corev1.ServicePort{{Port: 4317, Protocol: corev1.ProtocolUDP, TargetPort: intstr.FromInt32(8888)}},
	}}
	desired := &corev1.Service{Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 4317}}}}
	before := desired.DeepCopy()
	mutateService(existing, desired)
	assert.Equal(t, before, desired)
	assert.Equal(t, corev1.ServiceAffinityNone, existing.Spec.SessionAffinity)
	assert.Equal(t, ptr.To(corev1.ServiceInternalTrafficPolicyCluster), existing.Spec.InternalTrafficPolicy)
	assert.Equal(t, corev1.ProtocolTCP, existing.Spec.Ports[0].Protocol)
	assert.Equal(t, intstr.FromInt32(4317), existing.Spec.Ports[0].TargetPort)
}

func TestMutateDaemonsetAdditionalContainers(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.DaemonSet
		desired  appsv1.DaemonSet
	}{
		{
			name: "add container to daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "remove container from daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modify container in daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:1.0",
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing, tt.desired)
		})
	}
}

func TestMutateDeploymentAdditionalContainers(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.Deployment
		desired  appsv1.Deployment
	}{
		{
			name: "add container to deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "remove container from deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modify container in deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:1.0",
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing, tt.desired)
		})
	}
}

func TestMutateStatefulSetAdditionalContainers(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.StatefulSet
		desired  appsv1.StatefulSet
	}{
		{
			name: "add container to statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "remove container from statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modify container in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
								{
									Name:  "alpine",
									Image: "alpine:1.0",
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing, tt.desired)
		})
	}
}

func TestMutateDaemonsetAffinity(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.DaemonSet
		desired  appsv1.DaemonSet
	}{
		{
			name: "add affinity to daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"linux"},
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
			},
		},
		{
			name: "remove affinity from daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"linux"},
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
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modify affinity in daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"linux"},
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
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"windows"},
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
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing, tt.desired)
		})
	}
}

func TestMutateDeploymentAffinity(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.Deployment
		desired  appsv1.Deployment
	}{
		{
			name: "add affinity to deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"linux"},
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
			},
		},
		{
			name: "remove affinity from deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"linux"},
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
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modify affinity in deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"linux"},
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
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"windows"},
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
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing, tt.desired)
		})
	}
}

func TestMutateStatefulSetAffinity(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.StatefulSet
		desired  appsv1.StatefulSet
	}{
		{
			name: "add affinity to statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"linux"},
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
			},
		},
		{
			name: "remove affinity from statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"linux"},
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
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modify affinity in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"linux"},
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
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
							Affinity: &corev1.Affinity{
								NodeAffinity: &corev1.NodeAffinity{
									RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
										NodeSelectorTerms: []corev1.NodeSelectorTerm{
											{
												MatchFields: []corev1.NodeSelectorRequirement{
													{
														Key:      "kubernetes.io/os",
														Operator: corev1.NodeSelectorOpIn,
														Values:   []string{"windows"},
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
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing, tt.desired)
		})
	}
}

func TestMutateDaemonsetCollectorArgs(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.DaemonSet
		desired  appsv1.DaemonSet
	}{
		{
			name: "add argument to collector container in daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true"},
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=yes"},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "remove extra arg from collector container in daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=yes"},
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true"},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modify extra arg in collector container in daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=yes"},
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=no"},
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing, tt.desired)
		})
	}
}

func TestMutateDeploymentCollectorArgs(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.Deployment
		desired  appsv1.Deployment
	}{
		{
			name: "add argument to collector container in deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true"},
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=yes"},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "remove extra arg from collector container in deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=yes"},
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true"},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modify extra arg in collector container in deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=yes"},
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=no"},
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing, tt.desired)
		})
	}
}

func TestMutateStatefulSetCollectorArgs(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.StatefulSet
		desired  appsv1.StatefulSet
	}{
		{
			name: "add argument to collector container in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true"},
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=yes"},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "remove extra arg from collector container in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=yes"},
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true"},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modify extra arg in collector container in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=yes"},
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
									Args:  []string{"--default-arg=true", "extra-arg=no"},
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing, tt.desired)
		})
	}
}

func TestNoImmutableLabelChange(t *testing.T) {
	existingSelectorLabels := map[string]string{
		"app.kubernetes.io/component":  "opentelemetry-collector",
		"app.kubernetes.io/instance":   "default.deployment",
		"app.kubernetes.io/managed-by": "opentelemetry-operator",
		"app.kubernetes.io/part-of":    "opentelemetry",
	}
	desiredLabels := map[string]string{
		"app.kubernetes.io/component":  "opentelemetry-collector",
		"app.kubernetes.io/instance":   "default.deployment",
		"app.kubernetes.io/managed-by": "opentelemetry-operator",
		"app.kubernetes.io/part-of":    "opentelemetry",
		"extra-label":                  "true",
	}
	err := hasImmutableLabelChange(existingSelectorLabels, desiredLabels)
	require.NoError(t, err)
	assert.NoError(t, err)
}

func TestHasImmutableLabelChange(t *testing.T) {
	existingSelectorLabels := map[string]string{
		"app.kubernetes.io/component":  "opentelemetry-collector",
		"app.kubernetes.io/instance":   "default.deployment",
		"app.kubernetes.io/managed-by": "opentelemetry-operator",
		"app.kubernetes.io/part-of":    "opentelemetry",
	}
	desiredLabels := map[string]string{
		"app.kubernetes.io/component":  "opentelemetry-collector",
		"app.kubernetes.io/instance":   "default.deployment",
		"app.kubernetes.io/managed-by": "opentelemetry-operator",
		"app.kubernetes.io/part-of":    "not-opentelemetry",
	}
	err := hasImmutableLabelChange(existingSelectorLabels, desiredLabels)
	assert.Error(t, err)
}

func TestMissingImmutableLabelChange(t *testing.T) {
	existingSelectorLabels := map[string]string{
		"app.kubernetes.io/component":  "opentelemetry-collector",
		"app.kubernetes.io/instance":   "default.deployment",
		"app.kubernetes.io/managed-by": "opentelemetry-operator",
		"app.kubernetes.io/part-of":    "opentelemetry",
	}
	desiredLabels := map[string]string{
		"app.kubernetes.io/component":  "opentelemetry-collector",
		"app.kubernetes.io/instance":   "default.deployment",
		"app.kubernetes.io/managed-by": "opentelemetry-operator",
	}
	err := hasImmutableLabelChange(existingSelectorLabels, desiredLabels)
	assert.Error(t, err)
}

func TestMutateDaemonsetError(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.DaemonSet
		desired  appsv1.DaemonSet
	}{
		{
			name: "modified immutable label in daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.daemonset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.daemonset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.daemonset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.daemonset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "not-opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modified immutable selector in daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.daemonset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.daemonset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.daemonset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "not-opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.daemonset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			assert.Error(t, err)
		})
	}
}

func TestMutateDeploymentError(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.Deployment
		desired  appsv1.Deployment
	}{
		{
			name: "modified immutable label in deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.deployment",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.deployment",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "not-opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modified immutable selector in deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.deployment",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.deployment",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "not-opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			assert.Error(t, err)
		})
	}
}

func TestMutateStatefulSetError(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.StatefulSet
		desired  appsv1.StatefulSet
	}{
		{
			name: "modified immutable label in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.statefulset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.statefulset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.statefulset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.statefulset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "not-opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modified immutable selector in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.statefulset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.statefulset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.statefulset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "not-opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.statefulset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "modified immutable serviceName in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					ServiceName: "service-name",
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component": "opentelemetry-collector",
							"app.kubernetes.io/instance":  "default.statefulset",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component": "opentelemetry-collector",
								"app.kubernetes.io/instance":  "default.statefulset",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					ServiceName: "changed",
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component": "opentelemetry-collector",
							"app.kubernetes.io/instance":  "default.statefulset",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component": "opentelemetry-collector",
								"app.kubernetes.io/instance":  "default.statefulset",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			assert.Error(t, err)
		})
	}
}

func TestMutateStatefulSetPodManagementPolicy(t *testing.T) {
	// #4203: PodManagementPolicy is immutable, so a change on an existing
	// StatefulSet must be reported as an immutable change. That lets the
	// reconciler recreate the object instead of failing the update with a
	// forbidden error.
	existing := appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			CreationTimestamp: metav1.Now(),
			Name:              "statefulset",
		},
		Spec: appsv1.StatefulSetSpec{
			PodManagementPolicy: appsv1.OrderedReadyPodManagement,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{"app.kubernetes.io/instance": "default.statefulset"},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{"app.kubernetes.io/instance": "default.statefulset"},
				},
			},
		},
	}
	desired := existing.DeepCopy()
	desired.CreationTimestamp = metav1.Time{}
	desired.Spec.PodManagementPolicy = appsv1.ParallelPodManagement

	err := MutateFuncFor(&existing, desired)()
	assert.Error(t, err)
}

func TestMutateDaemonsetLabelChange(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.DaemonSet
		desired  appsv1.DaemonSet
	}{
		{
			name: "modified label in daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.daemonset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.daemonset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "existing",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.daemonset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.daemonset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "desired",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "new label in daemonset",
			existing: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.daemonset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.daemonset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "existing",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.DaemonSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "daemonset",
				},
				Spec: appsv1.DaemonSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.daemonset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.daemonset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "existing",
								"new-user-label":               "desired",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing.Spec, tt.desired.Spec)
		})
	}
}

func TestMutateDeploymentLabelChange(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.Deployment
		desired  appsv1.Deployment
	}{
		{
			name: "modified label in deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.deployment",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "existing",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.deployment",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "desired",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "new label in deployment",
			existing: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.deployment",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "existing",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{
					Name: "deployment",
				},
				Spec: appsv1.DeploymentSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.deployment",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.deployment",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "existing",
								"new-user-label":               "desired",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing.Spec, tt.desired.Spec)
		})
	}
}

func TestMutateStatefulSetLabelChange(t *testing.T) {
	tests := []struct {
		name     string
		existing appsv1.StatefulSet
		desired  appsv1.StatefulSet
	}{
		{
			name: "modified label in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.statefulset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.statefulset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "existing",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.statefulset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.statefulset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "desired",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
		{
			name: "new label in statefulset",
			existing: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					CreationTimestamp: metav1.Now(),
					Name:              "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.statefulset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.statefulset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "existing",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
			desired: appsv1.StatefulSet{
				ObjectMeta: metav1.ObjectMeta{
					Name: "statefulset",
				},
				Spec: appsv1.StatefulSetSpec{
					Selector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"app.kubernetes.io/component":  "opentelemetry-collector",
							"app.kubernetes.io/instance":   "default.statefulset",
							"app.kubernetes.io/managed-by": "opentelemetry-operator",
							"app.kubernetes.io/part-of":    "opentelemetry",
						},
					},
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Labels: map[string]string{
								"app.kubernetes.io/component":  "opentelemetry-collector",
								"app.kubernetes.io/instance":   "default.statefulset",
								"app.kubernetes.io/managed-by": "opentelemetry-operator",
								"app.kubernetes.io/part-of":    "opentelemetry",
								"user-label":                   "existing",
								"new-user-label":               "desired",
							},
						},
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "collector",
									Image: "collector:latest",
								},
							},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutateFn := MutateFuncFor(&tt.existing, &tt.desired)
			err := mutateFn()
			require.NoError(t, err)
			assert.Equal(t, tt.existing.Spec, tt.desired.Spec)
		})
	}
}

func TestMutateIngress(t *testing.T) {
	existing := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ingress",
			Annotations: map[string]string{
				"test":                "test123",
				"external.annotation": "should-be-preserved",
			},
			Labels: map[string]string{
				"external.label": "should-be-preserved",
			},
		},
		Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{
				{
					Host: "old.example.com",
				},
			},
		},
	}

	desired := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ingress",
			Annotations: map[string]string{
				"opentelemetry.annotation": "operator-managed",
			},
			Labels: map[string]string{
				"opentelemetry.label": "operator-managed",
			},
		},
		Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{
				{
					Host: "new.example.com",
				},
			},
		},
	}

	mutateFn := MutateFuncFor(existing, desired)
	err := mutateFn()
	require.NoError(t, err)

	assert.Equal(t, "test123", existing.Annotations["test"])
	assert.Equal(t, "should-be-preserved", existing.Annotations["external.annotation"])
	assert.Equal(t, "operator-managed", existing.Annotations["opentelemetry.annotation"])
	assert.Equal(t, "should-be-preserved", existing.Labels["external.label"])
	assert.Equal(t, "operator-managed", existing.Labels["opentelemetry.label"])
	assert.Equal(t, "new.example.com", existing.Spec.Rules[0].Host)
}

func TestMutateIngressClassName(t *testing.T) {
	existing := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ingress",
		},
		Spec: networkingv1.IngressSpec{
			IngressClassName: new("nginx"),
		},
	}

	desired := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-ingress",
		},
		Spec: networkingv1.IngressSpec{
			IngressClassName: new("traefik"),
		},
	}

	mutateFn := MutateFuncFor(existing, desired)
	err := mutateFn()
	require.NoError(t, err)

	require.NotNil(t, existing.Spec.IngressClassName)
	assert.Equal(t, "traefik", *existing.Spec.IngressClassName)
}

func TestGetMutateFunc_MutateNetworkPolicy(t *testing.T) {
	got := &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				"test": "test",
			},
			Annotations: map[string]string{
				"test": "test",
			},
		},
	}

	want := &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				"test":  "test",
				"other": "label",
			},
			Annotations: map[string]string{
				"test":  "test",
				"other": "annotation",
			},
		},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{
				MatchLabels: map[string]string{
					"x": "y",
				},
			},
		},
	}

	f := MutateFuncFor(got, want)
	err := f()
	require.NoError(t, err)

	// Partial mutation checks
	require.Exactly(t, got.Labels, want.Labels)
	require.Exactly(t, got.Annotations, want.Annotations)
	require.Exactly(t, got.Spec, want.Spec)
}

// TestMutatePodTemplateStripsOperatorStampedPrometheusAnnotations exercises the
// marker-gated strip introduced for the design pivot agreed in
// https://github.com/open-telemetry/opentelemetry-operator/pull/5069 (Refs #5043).
// When PodAnnotations stamps the default prometheus.io/* annotations it also stamps
// PrometheusAnnotationsAddedKey as an ownership marker. The mutate path only removes
// the prometheus.io/* keys when that marker is present on the existing pod template,
// so prom annotations the user supplied out of band are preserved.
func TestMutatePodTemplateStripsOperatorStampedPrometheusAnnotations(t *testing.T) {
	const (
		marker    = manifestutils.PrometheusAnnotationsAddedKey
		userKept  = "ops/internal-bookkeeping"
		userValue = "should-be-preserved-across-reconciles"
		sha256Key = "opentelemetry-operator-config/sha256"
		oldHash   = "old-hash"
		newHash   = "new-hash"
	)

	tests := []struct {
		name              string
		existingTemplate  corev1.PodTemplateSpec
		desiredTemplate   corev1.PodTemplateSpec
		expectAnnotations map[string]string
	}{
		{
			name: "marker present + disable transition removes prom annotations and marker, keeps user keys",
			existingTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"prometheus.io/scrape": "true",
						"prometheus.io/port":   "8888",
						"prometheus.io/path":   "/metrics",
						marker:                 "true",
						sha256Key:              oldHash,
						userKept:               userValue,
					},
				},
			},
			desiredTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						sha256Key: newHash,
					},
				},
			},
			expectAnnotations: map[string]string{
				sha256Key: newHash,
				userKept:  userValue,
			},
		},
		{
			name: "marker absent (out-of-band user prom annotations) leaves them intact on disable",
			existingTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"prometheus.io/scrape": "true",
						"prometheus.io/port":   "9090",
						"prometheus.io/path":   "/probe",
						sha256Key:              oldHash,
						userKept:               userValue,
					},
				},
			},
			desiredTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						sha256Key: newHash,
					},
				},
			},
			expectAnnotations: map[string]string{
				"prometheus.io/scrape": "true",
				"prometheus.io/port":   "9090",
				"prometheus.io/path":   "/probe",
				sha256Key:              newHash,
				userKept:               userValue,
			},
		},
		{
			name: "enable path keeps marker and prom annotations and user keys",
			existingTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"prometheus.io/scrape": "true",
						"prometheus.io/port":   "8888",
						"prometheus.io/path":   "/metrics",
						marker:                 "true",
						sha256Key:              oldHash,
						userKept:               userValue,
					},
				},
			},
			desiredTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"prometheus.io/scrape": "true",
						"prometheus.io/port":   "8888",
						"prometheus.io/path":   "/metrics",
						marker:                 "true",
						sha256Key:              newHash,
					},
				},
			},
			expectAnnotations: map[string]string{
				"prometheus.io/scrape": "true",
				"prometheus.io/port":   "8888",
				"prometheus.io/path":   "/metrics",
				marker:                 "true",
				sha256Key:              newHash,
				userKept:               userValue,
			},
		},
		{
			name: "upgrade compat: pre-upgrade prom annotations gain the marker on first reconcile under enable",
			existingTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"prometheus.io/scrape": "true",
						"prometheus.io/port":   "8888",
						"prometheus.io/path":   "/metrics",
						sha256Key:              oldHash,
						userKept:               userValue,
					},
				},
			},
			desiredTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"prometheus.io/scrape": "true",
						"prometheus.io/port":   "8888",
						"prometheus.io/path":   "/metrics",
						marker:                 "true",
						sha256Key:              newHash,
					},
				},
			},
			expectAnnotations: map[string]string{
				"prometheus.io/scrape": "true",
				"prometheus.io/port":   "8888",
				"prometheus.io/path":   "/metrics",
				marker:                 "true",
				sha256Key:              newHash,
				userKept:               userValue,
			},
		},
		{
			name: "upgrade + immediate disable: pre-upgrade prom annotations survive one toggle (marker never stamped)",
			existingTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"prometheus.io/scrape": "true",
						"prometheus.io/port":   "8888",
						"prometheus.io/path":   "/metrics",
						sha256Key:              oldHash,
						userKept:               userValue,
					},
				},
			},
			desiredTemplate: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						sha256Key: newHash,
					},
				},
			},
			expectAnnotations: map[string]string{
				"prometheus.io/scrape": "true",
				"prometheus.io/port":   "8888",
				"prometheus.io/path":   "/metrics",
				sha256Key:              newHash,
				userKept:               userValue,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			existing := tt.existingTemplate.DeepCopy()
			desired := tt.desiredTemplate.DeepCopy()
			err := mutatePodTemplate(existing, desired)
			require.NoError(t, err)
			assert.Exactly(t, tt.expectAnnotations, existing.Annotations)
		})
	}
}
