// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package collector

import (
	"testing"

	go_yaml "github.com/goccy/go-yaml"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	colfg "go.opentelemetry.io/collector/featuregate"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/certmanager"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
	"github.com/open-telemetry/opentelemetry-operator/pkg/constants"
	"github.com/open-telemetry/opentelemetry-operator/pkg/featuregate"
)

var metricContainerPort = corev1.ContainerPort{
	Name:          "metrics",
	ContainerPort: 8888,
	Protocol:      corev1.ProtocolTCP,
}

func TestContainerNewDefault(t *testing.T) {
	// prepare
	defaultConfig := `receivers:
  otlp:
    protocols:
    http:
    grpc:
  exporters:
    debug:
  service:
    pipelines:
      metrics:
        receivers: [otlp]
        exporters: [debug]`
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				Ports: []v1beta1.PortsSpec{
					{
						ServicePort: corev1.ServicePort{
							Name:     "metrics",
							Port:     8888,
							Protocol: corev1.ProtocolTCP,
						},
					},
				},
			},
			Config: mustUnmarshalToConfig(t, defaultConfig),
		},
	}
	cfg := config.Config{
		CollectorImage: "default-image",
	}

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Equal(t, "default-image", c.Image)
	assert.Equal(t, []corev1.ContainerPort{metricContainerPort}, c.Ports)
}

func TestContainerWithImageOverridden(t *testing.T) {
	// prepare
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				Image: "overridden-image",
			},
		},
	}
	cfg := config.Config{
		CollectorImage: "default-image",
	}
	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Equal(t, "overridden-image", c.Image)
}

func TestContainerCommandPassthrough(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Command: []string{"/usr/share/agent", "otel"},
		},
	}
	cfg := config.Config{CollectorImage: "default-image"}
	c := Container(cfg, testLogger, otelcol, true, nil)

	assert.Equal(t, []string{"/usr/share/agent", "otel"}, c.Command)
	assert.Contains(t, c.Args[0], "--config=")
}

func TestContainerCommandOmittedWhenUnset(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{Spec: v1beta1.OpenTelemetryCollectorSpec{}}
	c := Container(config.Config{CollectorImage: "default-image"}, testLogger, otelcol, true, nil)
	assert.Nil(t, c.Command)
}

func TestContainerCommandNameOnly(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Command: []string{"/otelcol"},
		},
	}
	c := Container(config.Config{CollectorImage: "default-image"}, testLogger, otelcol, true, nil)
	assert.Equal(t, []string{"/otelcol"}, c.Command)
}

func TestContainerPorts(t *testing.T) {
	goodConfig := `receivers:
  examplereceiver:
    endpoint: "0.0.0.0:12345"
exporters:
  debug:
service:
  pipelines:
    metrics:
      receivers: [examplereceiver]
      exporters: [debug]`

	tests := []struct {
		description   string
		specConfig    string
		specPorts     []v1beta1.PortsSpec
		expectedPorts []corev1.ContainerPort
	}{
		{
			description: "couldn't build ports from spec config",
			specConfig:  "",
			specPorts: []v1beta1.PortsSpec{
				{
					ServicePort: corev1.ServicePort{
						Name:     "metrics",
						Port:     8888,
						Protocol: corev1.ProtocolTCP,
					},
				},
			},
			expectedPorts: []corev1.ContainerPort{metricContainerPort},
		},
		{
			description: "ports in spec Config",
			specConfig:  goodConfig,
			specPorts:   nil,
			expectedPorts: []corev1.ContainerPort{
				{
					Name:          "examplereceiver",
					ContainerPort: 12345,
				},
				metricContainerPort,
			},
		},
		{
			description: "syslog receiver TCP listener",
			specConfig: `receivers:
  syslog/test:
    tcp:
      listen_address: "[::]:5142"
exporters:
  debug:
service:
  pipelines:
    logs:
      receivers: [syslog/test]
      exporters: [debug]
`,
			expectedPorts: []corev1.ContainerPort{
				metricContainerPort,
				{
					Name:          "syslog-test",
					ContainerPort: 5142,
					Protocol:      corev1.ProtocolTCP,
				},
			},
		},
		{
			description: "ports in spec ContainerPorts",
			specPorts: []v1beta1.PortsSpec{
				{
					ServicePort: corev1.ServicePort{
						Name:     "metrics",
						Port:     8888,
						Protocol: corev1.ProtocolTCP,
					},
				},
				{
					ServicePort: corev1.ServicePort{
						Name: "testport1",
						Port: 12345,
					},
				},
			},
			expectedPorts: []corev1.ContainerPort{
				metricContainerPort,
				{
					Name:          "testport1",
					ContainerPort: 12345,
				},
			},
		},
		{
			description: "ports in spec Config and ContainerPorts",
			specConfig:  goodConfig,
			specPorts: []v1beta1.PortsSpec{
				{
					ServicePort: corev1.ServicePort{
						Name: "testport1",
						Port: 12345,
					},
				},
				{
					ServicePort: corev1.ServicePort{
						Name:     "testport2",
						Port:     54321,
						Protocol: corev1.ProtocolUDP,
					},
				},
			},
			expectedPorts: []corev1.ContainerPort{
				metricContainerPort,
				{
					Name:          "testport1",
					ContainerPort: 12345,
				},
				{
					Name:          "testport2",
					ContainerPort: 54321,
					Protocol:      corev1.ProtocolUDP,
				},
			},
		},
		{
			description: "duplicate port name",
			specConfig:  goodConfig,
			specPorts: []v1beta1.PortsSpec{
				{
					ServicePort: corev1.ServicePort{
						Name: "testport1",
						Port: 12345,
					},
				},
				{
					ServicePort: corev1.ServicePort{
						Name: "testport1",
						Port: 11111,
					},
				},
			},
			expectedPorts: []corev1.ContainerPort{
				{
					Name:          "port-11111",
					ContainerPort: 11111,
				},
				metricContainerPort,
				{
					Name:          "testport1",
					ContainerPort: 12345,
				},
			},
		},
		{
			description: "prometheus exporter",
			specConfig: `exporters:
    prometheus:
        endpoint: "0.0.0.0:9090"
    debug:
service:
    pipelines:
        metrics:
            receivers: [otlp]
            exporters: [prometheus, debug]
`,
			specPorts: []v1beta1.PortsSpec{
				{
					ServicePort: corev1.ServicePort{
						Name:     "metrics",
						Port:     8888,
						Protocol: corev1.ProtocolTCP,
					},
				},
				{
					ServicePort: corev1.ServicePort{
						Name: "prometheus",
						Port: 9090,
					},
				},
			},
			expectedPorts: []corev1.ContainerPort{
				{
					Name:          "metrics",
					ContainerPort: 8888,
					Protocol:      corev1.ProtocolTCP,
				},
				{
					Name:          "prometheus",
					ContainerPort: 9090,
				},
			},
		},
		{
			description: "multiple prometheus exporters",
			specConfig: `exporters:
    prometheus/prod:
        endpoint: "0.0.0.0:9090"
    prometheus/dev:
        endpoint: "0.0.0.0:9091"
    debug:
service:
    pipelines:
        metrics:
            exporters: [prometheus/prod, prometheus/dev, debug]
`,
			specPorts: []v1beta1.PortsSpec{
				{
					ServicePort: corev1.ServicePort{
						Name:     "metrics",
						Port:     8888,
						Protocol: corev1.ProtocolTCP,
					},
				},
				{
					ServicePort: corev1.ServicePort{
						Name: "prometheus-dev",
						Port: 9091,
					},
				},
				{
					ServicePort: corev1.ServicePort{
						Name: "prometheus-prod",
						Port: 9090,
					},
				},
			},
			expectedPorts: []corev1.ContainerPort{
				metricContainerPort,
				{
					Name:          "prometheus-dev",
					ContainerPort: 9091,
				},
				{
					Name:          "prometheus-prod",
					ContainerPort: 9090,
				},
			},
		},
		{
			description: "prometheus RW exporter",
			specConfig: `exporters:
    prometheusremotewrite/prometheus:
        endpoint: http://prometheus-server.monitoring/api/v1/write`,
			specPorts: []v1beta1.PortsSpec{
				{
					ServicePort: corev1.ServicePort{
						Name:     "metrics",
						Port:     8888,
						Protocol: corev1.ProtocolTCP,
					},
				},
			},
			expectedPorts: []corev1.ContainerPort{metricContainerPort},
		},
		{
			description: "multiple prometheus exporters and prometheus RW exporter",
			specConfig: `---
exporters:
  prometheus/prod:
    endpoint: "0.0.0.0:9090"
  prometheus/dev:
    endpoint: "0.0.0.0:9091"
  prometheusremotewrite/prometheus:
    endpoint: "http://prometheus-server.monitoring/api/v1/write"
  debug:
service:
  pipelines:
    metrics:
      exporters: [prometheus/prod, prometheus/dev, prometheusremotewrite/prometheus, debug]`,
			specPorts: []v1beta1.PortsSpec{
				{
					ServicePort: corev1.ServicePort{
						Name:     "metrics",
						Port:     8888,
						Protocol: corev1.ProtocolTCP,
					},
				},
				{
					ServicePort: corev1.ServicePort{
						Name: "prometheus-dev",
						Port: 9091,
					},
				},
				{
					ServicePort: corev1.ServicePort{
						Name: "prometheus-prod",
						Port: 9090,
					},
				},
			},
			expectedPorts: []corev1.ContainerPort{
				metricContainerPort,
				{
					Name:          "prometheus-dev",
					ContainerPort: 9091,
				},
				{
					Name:          "prometheus-prod",
					ContainerPort: 9090,
				},
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.description, func(t *testing.T) {
			// prepare
			otelcol := v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: mustUnmarshalToConfig(t, testCase.specConfig),
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Ports: testCase.specPorts,
					},
				},
			}

			cfg := config.Config{
				CollectorImage: "default-image",
			}

			// test
			c := Container(cfg, testLogger, otelcol, true, nil)
			// verify
			assert.ElementsMatch(t, testCase.expectedPorts, c.Ports, testCase.description)
		})
	}
}

func TestContainerConfigFlagIsIgnored(t *testing.T) {
	// prepare
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				Args: map[string]string{
					"key":    "value",
					"config": "/some-custom-file.yaml",
				},
			},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Len(t, c.Args, 2)
	assert.Contains(t, c.Args, "--key=value")
	assert.NotContains(t, c.Args, "--config=/some-custom-file.yaml")
}

func TestContainerCustomVolumes(t *testing.T) {
	// prepare
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				VolumeMounts: []corev1.VolumeMount{{
					Name: "custom-volume-mount",
				}},
			},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Len(t, c.VolumeMounts, 2)
	assert.Equal(t, "custom-volume-mount", c.VolumeMounts[1].Name)
}

func TestContainerCustomConfigMapsVolumes(t *testing.T) {
	// prepare
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			ConfigMaps: []v1beta1.ConfigMapsSpec{{
				Name:      "test",
				MountPath: "/",
			}, {
				Name:      "test2",
				MountPath: "/dir",
			}},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Len(t, c.VolumeMounts, 3)
	assert.Equal(t, "configmap-test", c.VolumeMounts[1].Name)
	assert.Equal(t, "/var/conf/configmap-test", c.VolumeMounts[1].MountPath)
	assert.Equal(t, "configmap-test2", c.VolumeMounts[2].Name)
	assert.Equal(t, "/var/conf/dir/configmap-test2", c.VolumeMounts[2].MountPath)
}

func TestContainerCustomSecurityContext(t *testing.T) {
	// default config without security context
	c1 := Container(config.New(), testLogger, v1beta1.OpenTelemetryCollector{Spec: v1beta1.OpenTelemetryCollectorSpec{}}, true, nil)

	// verify
	assert.Nil(t, c1.SecurityContext)

	// prepare
	isPrivileged := true
	uid := int64(1234)

	// test
	c2 := Container(config.New(), testLogger, v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				SecurityContext: &corev1.SecurityContext{
					Privileged: &isPrivileged,
					RunAsUser:  &uid,
				},
			},
		},
	}, true, nil)

	// verify
	assert.NotNil(t, c2.SecurityContext)
	assert.True(t, *c2.SecurityContext.Privileged)
	assert.Equal(t, *c2.SecurityContext.RunAsUser, uid)
}

func TestContainerEnvVarsOverridden(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				Env: []corev1.EnvVar{
					{
						Name:  "foo",
						Value: "bar",
					},
				},
			},
		},
	}

	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Len(t, c.Env, 4)
	assert.Equal(t, "foo", c.Env[0].Name)
	assert.Equal(t, "bar", c.Env[0].Value)
	assert.Equal(t, "POD_NAME", c.Env[1].Name)
	assert.Equal(t, "GOMEMLIMIT", c.Env[2].Name)
	assert.Equal(t, "GOMAXPROCS", c.Env[3].Name)
}

func TestContainerDefaultEnvVars(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{},
	}

	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Len(t, c.Env, 3)
	assert.Equal(t, c.Env[0].Name, "POD_NAME")
	assert.Equal(t, c.Env[1].Name, "GOMEMLIMIT")
	assert.Equal(t, c.Env[2].Name, "GOMAXPROCS")
}

func TestContainerProxyEnvVars(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{},
	}

	cfg := config.New()
	cfg.ProxyEnvVars = []corev1.EnvVar{
		{Name: "NO_PROXY", Value: "localhost"},
		{Name: "no_proxy", Value: "localhost"},
	}

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	require.Len(t, c.Env, 5)
	assert.Equal(t, "POD_NAME", c.Env[0].Name)
	assert.Equal(t, "GOMEMLIMIT", c.Env[1].Name)
	assert.Equal(t, "GOMAXPROCS", c.Env[2].Name)
	assert.Equal(t, corev1.EnvVar{Name: "NO_PROXY", Value: "localhost"}, c.Env[3])
	assert.Equal(t, corev1.EnvVar{Name: "no_proxy", Value: "localhost"}, c.Env[4])
}

func TestContainerResourceRequirements(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				Resources: corev1.ResourceRequirements{
					Limits: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("100m"),
						corev1.ResourceMemory: resource.MustParse("128M"),
					},
					Requests: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("200m"),
						corev1.ResourceMemory: resource.MustParse("256M"),
					},
				},
			},
		},
	}

	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Equal(t, resource.MustParse("100m"), *c.Resources.Limits.Cpu())
	assert.Equal(t, resource.MustParse("128M"), *c.Resources.Limits.Memory())
	assert.Equal(t, resource.MustParse("200m"), *c.Resources.Requests.Cpu())
	assert.Equal(t, resource.MustParse("256M"), *c.Resources.Requests.Memory())
}

func TestContainerDefaultResourceRequirements(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{},
	}

	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Empty(t, c.Resources)
}

func TestContainerResizePolicy(t *testing.T) {
	resizePolicy := []corev1.ContainerResizePolicy{
		{
			ResourceName:  corev1.ResourceCPU,
			RestartPolicy: corev1.NotRequired,
		},
		{
			ResourceName:  corev1.ResourceMemory,
			RestartPolicy: corev1.RestartContainer,
		},
	}
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				ResizePolicy: resizePolicy,
			},
		},
	}

	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Equal(t, resizePolicy, c.ResizePolicy)
}

func TestContainerDefaultResizePolicy(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{},
	}

	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Empty(t, c.ResizePolicy)
}

func TestContainerArgs(t *testing.T) {
	// prepare
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				Args: map[string]string{
					"metrics-level": "detailed",
					"log-level":     "debug",
				},
			},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Contains(t, c.Args, "--metrics-level=detailed")
	assert.Contains(t, c.Args, "--log-level=debug")
}

func TestContainerOrderedArgs(t *testing.T) {
	// prepare a scenario where the debug level and a feature gate has been enabled
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				Args: map[string]string{
					"log-level":     "debug",
					"feature-gates": "+random-feature",
				},
			},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify that the first args is (always) the config, and the remaining args are ordered alphabetically
	// by the key
	assert.Equal(t, "--config=/conf/collector.yaml", c.Args[0])
	assert.Equal(t, "--feature-gates=+random-feature", c.Args[1])
	assert.Equal(t, "--log-level=debug", c.Args[2])
}

func TestContainerImagePullPolicy(t *testing.T) {
	// prepare
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				ImagePullPolicy: corev1.PullIfNotPresent,
			},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Equal(t, c.ImagePullPolicy, corev1.PullIfNotPresent)
}

func TestContainerEnvFrom(t *testing.T) {
	// prepare
	envFrom1 := corev1.EnvFromSource{
		SecretRef: &corev1.SecretEnvSource{
			LocalObjectReference: corev1.LocalObjectReference{
				Name: "env-as-secret",
			},
		},
	}
	envFrom2 := corev1.EnvFromSource{
		ConfigMapRef: &corev1.ConfigMapEnvSource{
			LocalObjectReference: corev1.LocalObjectReference{
				Name: "env-as-configmap",
			},
		},
	}
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				EnvFrom: []corev1.EnvFromSource{
					envFrom1,
					envFrom2,
				},
			},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Contains(t, c.EnvFrom, envFrom1)
	assert.Contains(t, c.EnvFrom, envFrom2)
}

func TestContainerProbe(t *testing.T) {
	// prepare
	initialDelaySeconds := int32(10)
	timeoutSeconds := int32(11)
	periodSeconds := int32(12)
	successThreshold := int32(13)
	failureThreshold := int32(14)
	terminationGracePeriodSeconds := int64(15)
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Config: mustUnmarshalToConfig(t, `extensions:
  health_check:
service:
  extensions: [health_check]`),
			LivenessProbe: &v1beta1.Probe{
				InitialDelaySeconds:           &initialDelaySeconds,
				TimeoutSeconds:                &timeoutSeconds,
				PeriodSeconds:                 &periodSeconds,
				SuccessThreshold:              &successThreshold,
				FailureThreshold:              &failureThreshold,
				TerminationGracePeriodSeconds: &terminationGracePeriodSeconds,
			},
			ReadinessProbe: &v1beta1.Probe{
				InitialDelaySeconds:           &initialDelaySeconds,
				TimeoutSeconds:                &timeoutSeconds,
				PeriodSeconds:                 &periodSeconds,
				SuccessThreshold:              &successThreshold,
				FailureThreshold:              &failureThreshold,
				TerminationGracePeriodSeconds: &terminationGracePeriodSeconds,
			},
			StartupProbe: &v1beta1.Probe{
				InitialDelaySeconds:           &initialDelaySeconds,
				TimeoutSeconds:                &timeoutSeconds,
				PeriodSeconds:                 &periodSeconds,
				SuccessThreshold:              &successThreshold,
				FailureThreshold:              &failureThreshold,
				TerminationGracePeriodSeconds: &terminationGracePeriodSeconds,
			},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// liveness
	assert.Equal(t, "/", c.LivenessProbe.HTTPGet.Path)
	assert.Equal(t, int32(13133), c.LivenessProbe.HTTPGet.Port.IntVal)
	assert.Equal(t, "", c.LivenessProbe.HTTPGet.Host)

	assert.Equal(t, initialDelaySeconds, c.LivenessProbe.InitialDelaySeconds)
	assert.Equal(t, timeoutSeconds, c.LivenessProbe.TimeoutSeconds)
	assert.Equal(t, periodSeconds, c.LivenessProbe.PeriodSeconds)
	assert.Equal(t, successThreshold, c.LivenessProbe.SuccessThreshold)
	assert.Equal(t, failureThreshold, c.LivenessProbe.FailureThreshold)
	assert.Equal(t, terminationGracePeriodSeconds, *c.LivenessProbe.TerminationGracePeriodSeconds)

	// rediness
	assert.Equal(t, "/", c.ReadinessProbe.HTTPGet.Path)
	assert.Equal(t, int32(13133), c.ReadinessProbe.HTTPGet.Port.IntVal)
	assert.Equal(t, "", c.ReadinessProbe.HTTPGet.Host)

	assert.Equal(t, initialDelaySeconds, c.ReadinessProbe.InitialDelaySeconds)
	assert.Equal(t, timeoutSeconds, c.ReadinessProbe.TimeoutSeconds)
	assert.Equal(t, periodSeconds, c.ReadinessProbe.PeriodSeconds)
	assert.Equal(t, successThreshold, c.ReadinessProbe.SuccessThreshold)
	assert.Equal(t, failureThreshold, c.ReadinessProbe.FailureThreshold)
	assert.Equal(t, terminationGracePeriodSeconds, *c.ReadinessProbe.TerminationGracePeriodSeconds)

	// startup
	assert.Equal(t, "/", c.StartupProbe.HTTPGet.Path)
	assert.Equal(t, int32(13133), c.StartupProbe.HTTPGet.Port.IntVal)
	assert.Equal(t, "", c.StartupProbe.HTTPGet.Host)

	assert.Equal(t, initialDelaySeconds, c.StartupProbe.InitialDelaySeconds)
	assert.Equal(t, timeoutSeconds, c.StartupProbe.TimeoutSeconds)
	assert.Equal(t, periodSeconds, c.StartupProbe.PeriodSeconds)
	assert.Equal(t, successThreshold, c.StartupProbe.SuccessThreshold)
	assert.Equal(t, failureThreshold, c.StartupProbe.FailureThreshold)
	assert.Equal(t, terminationGracePeriodSeconds, *c.StartupProbe.TerminationGracePeriodSeconds)
}

func TestContainerProbeEmptyConfig(t *testing.T) {
	// prepare

	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Config: mustUnmarshalToConfig(t, `extensions:
  health_check:
service:
  extensions: [health_check]`),
			LivenessProbe:  &v1beta1.Probe{},
			ReadinessProbe: &v1beta1.Probe{},
			StartupProbe:   &v1beta1.Probe{},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// liveness
	assert.Equal(t, "/", c.LivenessProbe.HTTPGet.Path)
	assert.Equal(t, int32(13133), c.LivenessProbe.HTTPGet.Port.IntVal)
	assert.Equal(t, "", c.LivenessProbe.HTTPGet.Host)
	// readiness
	assert.Equal(t, "/", c.ReadinessProbe.HTTPGet.Path)
	assert.Equal(t, int32(13133), c.ReadinessProbe.HTTPGet.Port.IntVal)
	assert.Equal(t, "", c.ReadinessProbe.HTTPGet.Host)
	// startup
	assert.Equal(t, "/", c.StartupProbe.HTTPGet.Path)
	assert.Equal(t, int32(13133), c.StartupProbe.HTTPGet.Port.IntVal)
	assert.Equal(t, "", c.StartupProbe.HTTPGet.Host)
}

func TestContainerProbeNoConfig(t *testing.T) {
	// prepare
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Config: mustUnmarshalToConfig(t, `extensions:
  health_check:
service:
  extensions: [health_check]`),
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	// verify
	assert.Equal(t, "/", c.LivenessProbe.HTTPGet.Path)
	assert.Equal(t, int32(13133), c.LivenessProbe.HTTPGet.Port.IntVal)
	assert.Equal(t, "", c.LivenessProbe.HTTPGet.Host)
}

func TestContainerLifecycle(t *testing.T) {
	// prepare
	otelcol := v1beta1.OpenTelemetryCollector{
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				Lifecycle: &corev1.Lifecycle{
					PostStart: &corev1.LifecycleHandler{
						Exec: &corev1.ExecAction{Command: []string{"sh", "sleep 100"}},
					},
					PreStop: &corev1.LifecycleHandler{
						Exec: &corev1.ExecAction{Command: []string{"sh", "sleep 300"}},
					},
				},
			},
		},
	}
	cfg := config.New()

	// test
	c := Container(cfg, testLogger, otelcol, true, nil)

	expectedLifecycleHooks := corev1.Lifecycle{
		PostStart: &corev1.LifecycleHandler{
			Exec: &corev1.ExecAction{Command: []string{"sh", "sleep 100"}},
		},
		PreStop: &corev1.LifecycleHandler{
			Exec: &corev1.ExecAction{Command: []string{"sh", "sleep 300"}},
		},
	}

	// verify
	assert.Equal(t, expectedLifecycleHooks, *c.Lifecycle)
}

func mustUnmarshalToConfig(t *testing.T, config string) v1beta1.Config {
	cfg := v1beta1.Config{}
	if err := go_yaml.Unmarshal([]byte(config), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestContainerWithCertManagerAvailable(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{}

	cfg := config.Config{
		CertManagerAvailability: certmanager.Available,
	}

	ta := &v1alpha1.TargetAllocator{}
	ta.Spec.Mtls = &v1beta1.TargetAllocatorMTLS{Enabled: true}

	c := Container(cfg, testLogger, otelcol, true, ta)

	assert.Contains(t, c.VolumeMounts, corev1.VolumeMount{
		Name:      naming.TAClientCertificate(""),
		MountPath: constants.TACollectorTLSDirPath,
	})
}

func TestContainerWithCertManagerAvailableAndTargetAllocatorNameDiffers(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{}
	otelcol.Name = "test-collector"

	cfg := config.Config{
		CertManagerAvailability: certmanager.Available,
	}

	ta := &v1alpha1.TargetAllocator{}
	ta.Name = "test-targetallocator"
	ta.Spec.Mtls = &v1beta1.TargetAllocatorMTLS{Enabled: true}

	c := Container(cfg, testLogger, otelcol, true, ta)

	assert.Contains(t, c.VolumeMounts, corev1.VolumeMount{
		Name:      naming.TAClientCertificate(ta.Name),
		MountPath: constants.TACollectorTLSDirPath,
	})
}

func TestContainerWithMTLSEnabledButNilTA(t *testing.T) {
	otelcol := v1beta1.OpenTelemetryCollector{}

	cfg := config.Config{
		CertManagerAvailability: certmanager.Available,
	}

	c := Container(cfg, testLogger, otelcol, true, nil)

	assert.NotContains(t, c.VolumeMounts, corev1.VolumeMount{
		Name:      naming.TAClientCertificate(""),
		MountPath: constants.TACollectorTLSDirPath,
	})
}

func TestGetEnvironmentVariables(t *testing.T) {
	tests := []struct {
		name                 string
		otelcol              v1beta1.OpenTelemetryCollector
		cfg                  config.Config
		enableSetGolangFlags bool
		expectedEnvVars      []corev1.EnvVar
	}{
		{
			name: "default environment variables",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{},
			},
			expectedEnvVars: []corev1.EnvVar{
				{
					Name: "POD_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.name",
						},
					},
				},
				{
					Name: "GOMEMLIMIT",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.memory",
							ContainerName: naming.Container(),
						},
					},
				},
				{
					Name: "GOMAXPROCS",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.cpu",
							ContainerName: naming.Container(),
						},
					},
				},
			},
		},
		{
			name: "with target allocator enabled",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					TargetAllocator: v1beta1.TargetAllocatorEmbedded{
						Enabled: true,
					},
				},
			},
			expectedEnvVars: []corev1.EnvVar{
				{
					Name: "POD_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.name",
						},
					},
				},
				{
					Name: "GOMEMLIMIT",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.memory",
							ContainerName: naming.Container(),
						},
					},
				},
				{
					Name: "GOMAXPROCS",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.cpu",
							ContainerName: naming.Container(),
						},
					},
				},
			},
		},
		{
			name: "with golang flags feature gate enabled",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{},
			},
			enableSetGolangFlags: true,
			expectedEnvVars: []corev1.EnvVar{
				{
					Name: "POD_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.name",
						},
					},
				},
				{
					Name: "GOMEMLIMIT",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.memory",
							ContainerName: naming.Container(),
						},
					},
				},
				{
					Name: "GOMAXPROCS",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.cpu",
							ContainerName: naming.Container(),
						},
					},
				},
			},
		},
		{
			name: "with user defined environment variables",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Env: []corev1.EnvVar{
							{
								Name:  "POD_NAME",
								Value: "custom-pod-name",
							},
							{
								Name:  "GOMEMLIMIT",
								Value: "1Gi",
							},
						},
					},
				},
			},
			enableSetGolangFlags: true,
			expectedEnvVars: []corev1.EnvVar{
				{
					Name:  "POD_NAME",
					Value: "custom-pod-name",
				},
				{
					Name:  "GOMEMLIMIT",
					Value: "1Gi",
				},
				{
					Name: "GOMAXPROCS",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.cpu",
							ContainerName: naming.Container(),
						},
					},
				},
			},
		},
		{
			name: "with cgroup_runtime extension enabled",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: mustUnmarshalToConfig(t, `extensions:
  cgroup_runtime:
    gomemlimit:
      ratio: 0.5
service:
  extensions: [cgroup_runtime]
`),
				},
			},
			enableSetGolangFlags: true,
			expectedEnvVars: []corev1.EnvVar{
				{
					Name: "POD_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.name",
						},
					},
				},
			},
		},
		{
			name: "with deprecated cgroupruntime type and gomemlimit disabled",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: mustUnmarshalToConfig(t, `extensions:
  cgroupruntime/custom:
    gomemlimit:
      enabled: false
service:
  extensions: [cgroupruntime/custom]
`),
				},
			},
			enableSetGolangFlags: true,
			expectedEnvVars: []corev1.EnvVar{
				{
					Name: "POD_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.name",
						},
					},
				},
				{
					Name: "GOMEMLIMIT",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.memory",
							ContainerName: naming.Container(),
						},
					},
				},
			},
		},
		{
			name: "with cgroup_runtime extension defined but not enabled",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: mustUnmarshalToConfig(t, `extensions:
  cgroup_runtime: {}
service:
  extensions: []
`),
				},
			},
			enableSetGolangFlags: true,
			expectedEnvVars: []corev1.EnvVar{
				{
					Name: "POD_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.name",
						},
					},
				},
				{
					Name: "GOMEMLIMIT",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.memory",
							ContainerName: naming.Container(),
						},
					},
				},
				{
					Name: "GOMAXPROCS",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.cpu",
							ContainerName: naming.Container(),
						},
					},
				},
			},
		},
		{
			name: "proxy environment variables",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{},
			},
			expectedEnvVars: []corev1.EnvVar{
				{
					Name: "POD_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.name",
						},
					},
				},
				{
					Name: "GOMEMLIMIT",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.memory",
							ContainerName: naming.Container(),
						},
					},
				},
				{
					Name: "GOMAXPROCS",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.cpu",
							ContainerName: naming.Container(),
						},
					},
				},
				{Name: "HTTP_PROXY", Value: "http://proxy.example.com"},
				{Name: "http_proxy", Value: "http://proxy.example.com"},
				{Name: "NO_PROXY", Value: "localhost"},
				{Name: "no_proxy", Value: "localhost"},
			},
			cfg: config.Config{
				ProxyEnvVars: []corev1.EnvVar{
					{Name: "HTTP_PROXY", Value: "http://proxy.example.com"},
					{Name: "http_proxy", Value: "http://proxy.example.com"},
					{Name: "NO_PROXY", Value: "localhost"},
					{Name: "no_proxy", Value: "localhost"},
				},
			},
		},
		{
			name: "with env vars from config",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: mustUnmarshalToConfig(t, `receivers:
  kubeletstats:
    collection_interval: 20s
    initial_delay: 1s
    auth_type: "tls"
    ca_file: "/path/to/ca.crt"
    key_file: "/path/to/apiserver.key"
    cert_file: "/path/to/apiserver.crt"
    endpoint: "https://192.168.64.1:10250"
    insecure_skip_verify: true
service:
    pipelines:
        metrics:
            receivers: [kubeletstats]
`),
				},
			},
			expectedEnvVars: []corev1.EnvVar{
				{
					Name: "POD_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.name",
						},
					},
				},
				{
					Name: "GOMEMLIMIT",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.memory",
							ContainerName: naming.Container(),
						},
					},
				},
				{
					Name: "GOMAXPROCS",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.cpu",
							ContainerName: naming.Container(),
						},
					},
				},
				{
					Name: "K8S_NODE_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "spec.nodeName",
						},
					},
				},
			},
		},
		{
			name: "with env vars from config and defined from user",
			otelcol: v1beta1.OpenTelemetryCollector{
				Spec: v1beta1.OpenTelemetryCollectorSpec{
					Config: mustUnmarshalToConfig(t, `receivers:
  kubeletstats:
    collection_interval: 20s
    initial_delay: 1s
    auth_type: "tls"
    ca_file: "/path/to/ca.crt"
    key_file: "/path/to/apiserver.key"
    cert_file: "/path/to/apiserver.crt"
    endpoint: "https://192.168.64.1:10250"
    insecure_skip_verify: true
service:
    pipelines:
        metrics:
            receivers: [kubeletstats]
`),
					OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
						Env: []corev1.EnvVar{
							{
								Name:  "K8S_NODE_NAME",
								Value: "custom-node-name",
							},
						},
					},
				},
			},
			expectedEnvVars: []corev1.EnvVar{
				{
					Name: "POD_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "metadata.name",
						},
					},
				},
				// We expect the inferred var to be ignored
				// and use the one provided by the user
				{
					Name:  "K8S_NODE_NAME",
					Value: "custom-node-name",
				},
				{
					Name: "GOMEMLIMIT",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.memory",
							ContainerName: naming.Container(),
						},
					},
				},
				{
					Name: "GOMAXPROCS",
					ValueFrom: &corev1.EnvVarSource{
						ResourceFieldRef: &corev1.ResourceFieldSelector{
							Resource:      "limits.cpu",
							ContainerName: naming.Container(),
						},
					},
				},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := colfg.GlobalRegistry()
			if test.enableSetGolangFlags {
				originalVal := featuregate.SetGolangFlags.IsEnabled()
				require.NoError(t, registry.Set(featuregate.SetGolangFlags.ID(), true))
				t.Cleanup(func() {
					require.NoError(t, registry.Set(featuregate.SetGolangFlags.ID(), originalVal))
				})
			}

			envVars := getContainerEnvVars(test.cfg, test.otelcol, testLogger)
			assert.ElementsMatch(t, test.expectedEnvVars, envVars)
		})
	}
}
