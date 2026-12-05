// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package instrumentation

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
)

func TestInjectGoSDK(t *testing.T) {
	tests := []struct {
		name string
		v1alpha1.Go
		pod      corev1.Pod
		expected corev1.Pod
		err      error
		config   config.Config
	}{
		{
			name: "shared process namespace disabled",
			Go:   v1alpha1.Go{Image: "foo/bar:1", Env: []corev1.EnvVar{}},
			pod: corev1.Pod{
				Spec: corev1.PodSpec{
					ShareProcessNamespace: new(false),
				},
			},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					ShareProcessNamespace: new(false),
				},
			},
			err: errors.New("shared process namespace has been explicitly disabled"),
		},
		{
			name: "using go-container-names",
			Go:   v1alpha1.Go{Image: "foo/bar:1", Env: []corev1.EnvVar{}},
			pod: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/go-container-names": "foo,bar",
					},
				},
			},
			expected: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/go-container-names": "foo,bar",
					},
				},
			},
			err: errors.New("go instrumentation cannot be injected into a pod, multiple containers configured"),
			config: config.Config{
				EnableMultiInstrumentation: true,
			},
		},
		{
			name: "using container-names",
			Go:   v1alpha1.Go{Image: "foo/bar:1", Env: []corev1.EnvVar{}},
			pod: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/container-names": "foo,bar",
					},
				},
			},
			expected: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/container-names": "foo,bar",
					},
				},
			},
			err: errors.New("go instrumentation cannot be injected into a pod, multiple containers configured"),
		},
		{
			name: "pod annotation takes precedence",
			Go: v1alpha1.Go{
				Image: "foo/bar:1",
				Env: []corev1.EnvVar{
					{
						Name:  "OTEL_GO_AUTO_TARGET_EXE",
						Value: "foo",
					},
				},
				Resources: testResourceRequirements,
			},
			pod: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/otel-go-auto-target-exe": "bar",
					},
				},
			},
			expected: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/otel-go-auto-target-exe": "bar",
					},
				},
				Spec: corev1.PodSpec{
					ShareProcessNamespace: new(true),
					Containers: []corev1.Container{
						{
							Name:      sideCarName,
							Resources: testResourceRequirements,
							Image:     "foo/bar:1",
							SecurityContext: &corev1.SecurityContext{
								RunAsUser:  new(int64(0)),
								Privileged: new(true),
							},
							VolumeMounts: []corev1.VolumeMount{
								{
									MountPath: "/sys/kernel/debug",
									Name:      kernelDebugVolumeName,
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  "OTEL_GO_AUTO_TARGET_EXE",
									Value: "bar",
								},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: kernelDebugVolumeName,
							VolumeSource: corev1.VolumeSource{
								HostPath: &corev1.HostPathVolumeSource{
									Path: kernelDebugVolumePath,
								},
							},
						},
					},
				},
			},
			config: config.Config{
				Internal: config.Internal{
					NativeSidecarSupport: false,
				},
			},
		},
		{
			name: "pod annotation takes precedence (native sidecar containers)",
			Go: v1alpha1.Go{
				Image: "foo/bar:1",
				Env: []corev1.EnvVar{
					{
						Name:  "OTEL_GO_AUTO_TARGET_EXE",
						Value: "foo",
					},
				},
				Resources: testResourceRequirements,
			},
			pod: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/otel-go-auto-target-exe": "bar",
					},
				},
			},
			expected: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/otel-go-auto-target-exe": "bar",
					},
				},
				Spec: corev1.PodSpec{
					ShareProcessNamespace: new(true),
					InitContainers: []corev1.Container{
						{
							Name:      sideCarName,
							Resources: testResourceRequirements,
							Image:     "foo/bar:1",
							SecurityContext: &corev1.SecurityContext{
								RunAsUser:  new(int64(0)),
								Privileged: new(true),
							},
							VolumeMounts: []corev1.VolumeMount{
								{
									MountPath: "/sys/kernel/debug",
									Name:      kernelDebugVolumeName,
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  "OTEL_GO_AUTO_TARGET_EXE",
									Value: "bar",
								},
							},
							RestartPolicy: new(corev1.ContainerRestartPolicyAlways),
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: kernelDebugVolumeName,
							VolumeSource: corev1.VolumeSource{
								HostPath: &corev1.HostPathVolumeSource{
									Path: kernelDebugVolumePath,
								},
							},
						},
					},
				},
			},
			config: config.Config{
				Internal: config.Internal{
					NativeSidecarSupport: true,
				},
			},
		},
		{
			name: "use instrumentation env var",
			Go: v1alpha1.Go{
				Image: "foo/bar:1",
				Env: []corev1.EnvVar{
					{
						Name:  "OTEL_GO_AUTO_TARGET_EXE",
						Value: "foo",
					},
				},
			},
			pod: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/go-container-names": "foo",
					},
				},
			},
			expected: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/go-container-names": "foo",
					},
				},
				Spec: corev1.PodSpec{
					ShareProcessNamespace: new(true),
					Containers: []corev1.Container{
						{
							Name:  sideCarName,
							Image: "foo/bar:1",
							SecurityContext: &corev1.SecurityContext{
								RunAsUser:  new(int64(0)),
								Privileged: new(true),
							},
							VolumeMounts: []corev1.VolumeMount{
								{
									MountPath: "/sys/kernel/debug",
									Name:      kernelDebugVolumeName,
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  "OTEL_GO_AUTO_TARGET_EXE",
									Value: "foo",
								},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: kernelDebugVolumeName,
							VolumeSource: corev1.VolumeSource{
								HostPath: &corev1.HostPathVolumeSource{
									Path: kernelDebugVolumePath,
								},
							},
						},
					},
				},
			},
			config: config.Config{
				Internal: config.Internal{
					NativeSidecarSupport: false,
				},
			},
		},
		{
			name: "use instrumentation env var (native sidecar containers)",
			Go: v1alpha1.Go{
				Image: "foo/bar:1",
				Env: []corev1.EnvVar{
					{
						Name:  "OTEL_GO_AUTO_TARGET_EXE",
						Value: "foo",
					},
				},
			},
			pod: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/go-container-names": "foo",
					},
				},
			},
			expected: corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: map[string]string{
						"instrumentation.opentelemetry.io/go-container-names": "foo",
					},
				},
				Spec: corev1.PodSpec{
					ShareProcessNamespace: new(true),
					InitContainers: []corev1.Container{
						{
							Name:  sideCarName,
							Image: "foo/bar:1",
							SecurityContext: &corev1.SecurityContext{
								RunAsUser:  new(int64(0)),
								Privileged: new(true),
							},
							VolumeMounts: []corev1.VolumeMount{
								{
									MountPath: "/sys/kernel/debug",
									Name:      kernelDebugVolumeName,
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  "OTEL_GO_AUTO_TARGET_EXE",
									Value: "foo",
								},
							},
							RestartPolicy: new(corev1.ContainerRestartPolicyAlways),
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: kernelDebugVolumeName,
							VolumeSource: corev1.VolumeSource{
								HostPath: &corev1.HostPathVolumeSource{
									Path: kernelDebugVolumePath,
								},
							},
						},
					},
				},
			},
			config: config.Config{
				Internal: config.Internal{
					NativeSidecarSupport: true,
				},
			},
		},
		{
			name: "inject env vars",
			Go: v1alpha1.Go{
				Image: "foo/bar:1",
				Env: []corev1.EnvVar{
					{
						Name:  "OTEL_1",
						Value: "foo",
					},
					{
						Name:  "OTEL_2",
						Value: "bar",
					},
				},
			},
			pod: corev1.Pod{},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					ShareProcessNamespace: new(true),
					Containers: []corev1.Container{
						{
							Name:  sideCarName,
							Image: "foo/bar:1",
							SecurityContext: &corev1.SecurityContext{
								RunAsUser:  new(int64(0)),
								Privileged: new(true),
							},
							VolumeMounts: []corev1.VolumeMount{
								{
									MountPath: "/sys/kernel/debug",
									Name:      kernelDebugVolumeName,
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  "OTEL_1",
									Value: "foo",
								},
								{
									Name:  "OTEL_2",
									Value: "bar",
								},
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: kernelDebugVolumeName,
							VolumeSource: corev1.VolumeSource{
								HostPath: &corev1.HostPathVolumeSource{
									Path: kernelDebugVolumePath,
								},
							},
						},
					},
				},
			},
			config: config.Config{
				Internal: config.Internal{
					NativeSidecarSupport: false,
				},
			},
		},
		{
			name: "inject env vars (native sidecar containers)",
			Go: v1alpha1.Go{
				Image: "foo/bar:1",
				Env: []corev1.EnvVar{
					{
						Name:  "OTEL_1",
						Value: "foo",
					},
					{
						Name:  "OTEL_2",
						Value: "bar",
					},
				},
			},
			pod: corev1.Pod{},
			expected: corev1.Pod{
				Spec: corev1.PodSpec{
					ShareProcessNamespace: new(true),
					InitContainers: []corev1.Container{
						{
							Name:  sideCarName,
							Image: "foo/bar:1",
							SecurityContext: &corev1.SecurityContext{
								RunAsUser:  new(int64(0)),
								Privileged: new(true),
							},
							VolumeMounts: []corev1.VolumeMount{
								{
									MountPath: "/sys/kernel/debug",
									Name:      kernelDebugVolumeName,
								},
							},
							Env: []corev1.EnvVar{
								{
									Name:  "OTEL_1",
									Value: "foo",
								},
								{
									Name:  "OTEL_2",
									Value: "bar",
								},
							},
							RestartPolicy: new(corev1.ContainerRestartPolicyAlways),
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: kernelDebugVolumeName,
							VolumeSource: corev1.VolumeSource{
								HostPath: &corev1.HostPathVolumeSource{
									Path: kernelDebugVolumePath,
								},
							},
						},
					},
				},
			},
			config: config.Config{
				Internal: config.Internal{
					NativeSidecarSupport: true,
				},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pod, err := injectGoSDK(test.Go, test.pod, test.config, v1alpha1.InstrumentationSpec{})
			assert.Equal(t, test.expected, pod)
			assert.Equal(t, test.err, err)
		})
	}
}
