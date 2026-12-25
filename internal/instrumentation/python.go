// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package instrumentation

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
)

const (
	envPythonPath                    = "PYTHONPATH"
	envOtelTracesExporter            = "OTEL_TRACES_EXPORTER"
	envOtelMetricsExporter           = "OTEL_METRICS_EXPORTER"
	envOtelLogsExporter              = "OTEL_LOGS_EXPORTER"
	envOtelExporterOTLPProtocol      = "OTEL_EXPORTER_OTLP_PROTOCOL"
	glibcLinuxAutoInstrumentationSrc = "/autoinstrumentation"
	muslLinuxAutoInstrumentationSrc  = "/autoinstrumentation-musl"
	pythonPathPrefix                 = "/otel-auto-instrumentation-python/opentelemetry/instrumentation/auto_instrumentation"
	pythonPathSuffix                 = "/otel-auto-instrumentation-python"
	pythonInstrMountPath             = "/otel-auto-instrumentation-python"
	pythonVolumeName                 = volumeName + "-python"
	pythonInitContainerName          = initContainerName + "-python"
	glibcLinux                       = "glibc"
	muslLinux                        = "musl"
)

func pythonInstrumentationSrc(platform, abi string) (string, error) {
	var src string
	switch platform {
	case "", glibcLinux:
		src = glibcLinuxAutoInstrumentationSrc
	case muslLinux:
		src = muslLinuxAutoInstrumentationSrc
	default:
		return "", fmt.Errorf("provided %s annotation value '%s' is not supported", annotationPythonPlatform, platform)
	}

	switch abi {
	case "", "abi3":
		return src + "/.", nil
	case "abi3t":
		return src + "-abi3t/.", nil
	default:
		return "", fmt.Errorf("provided %s annotation value '%s' is not supported", annotationPythonABI, abi)
	}
}

func injectPythonSDKToContainer(pythonSpec v1alpha1.Python, container *corev1.Container) error {
	volume := instrVolume(pythonSpec.VolumeClaimTemplate, pythonVolumeName, pythonSpec.VolumeSizeLimit)

	err := validateContainerEnv(container.Env, envPythonPath)
	if err != nil {
		return err
	}

	// inject Python instrumentation spec env vars.
	container.Env = appendIfNotSet(container.Env, pythonSpec.Env...)

	idx := getIndexOfEnv(container.Env, envPythonPath)
	if idx == -1 {
		container.Env = append(container.Env, corev1.EnvVar{
			Name:  envPythonPath,
			Value: fmt.Sprintf("%s:%s", pythonPathPrefix, pythonPathSuffix),
		})
	} else if idx > -1 {
		container.Env[idx].Value = fmt.Sprintf("%s:%s:%s", pythonPathPrefix, container.Env[idx].Value, pythonPathSuffix)
	}

	container.VolumeMounts = append(container.VolumeMounts, corev1.VolumeMount{
		Name:      volume.Name,
		MountPath: pythonInstrMountPath,
	})
	return nil
}

func injectPythonSDKToPod(pythonSpec v1alpha1.Python, pod corev1.Pod, firstContainerName, autoInstrumentationSrc string, instSpec v1alpha1.InstrumentationSpec) corev1.Pod {
	volume := instrVolume(pythonSpec.VolumeClaimTemplate, pythonVolumeName, pythonSpec.VolumeSizeLimit)

	// We just inject Volumes and init containers for the first processed container.
	if isInitContainerMissing(pod, pythonInitContainerName) {
		pod.Spec.Volumes = append(pod.Spec.Volumes, volume)

		initContainer := corev1.Container{
			Name:      pythonInitContainerName,
			Image:     pythonSpec.Image,
			Command:   []string{"cp", "-r", autoInstrumentationSrc, pythonInstrMountPath},
			Resources: pythonSpec.Resources,
			VolumeMounts: []corev1.VolumeMount{{
				Name:      volume.Name,
				MountPath: pythonInstrMountPath,
			}},
			ImagePullPolicy: instSpec.ImagePullPolicy,
		}

		pod.Spec.InitContainers = insertInitContainer(&pod, initContainer, firstContainerName)
	}
	return pod
}

// injectPythonSDK injects Python instrumentation into the specified containers.
// Containers must point into the provided pod and be ordered with init containers first.
func injectPythonSDK(pythonSpec v1alpha1.Python, pod *corev1.Pod, containers []*corev1.Container, platform, abi string, instSpec v1alpha1.InstrumentationSpec) error {
	src, err := pythonInstrumentationSrc(platform, abi)
	if err != nil {
		return err
	}
	for _, container := range containers {
		if err := injectPythonSDKToContainer(pythonSpec, container); err != nil {
			return err
		}
	}
	if len(containers) > 0 {
		*pod = injectPythonSDKToPod(pythonSpec, *pod, containers[0].Name, src, instSpec)
	}
	return nil
}

func getDefaultPythonEnvVars() []corev1.EnvVar {
	return []corev1.EnvVar{
		// Set OTEL_EXPORTER_OTLP_PROTOCOL to http/protobuf if not set by user because it is what our autoinstrumentation supports.
		{
			Name:  envOtelExporterOTLPProtocol,
			Value: "http/protobuf",
		},
		// Set OTEL_TRACES_EXPORTER to otlp exporter if not set by user because it is what our autoinstrumentation supports.
		{
			Name:  envOtelTracesExporter,
			Value: "otlp",
		},
		// Set OTEL_METRICS_EXPORTER to otlp exporter if not set by user because it is what our autoinstrumentation supports.
		{
			Name:  envOtelMetricsExporter,
			Value: "otlp",
		},
		// Set OTEL_LOGS_EXPORTER to otlp exporter if not set by user because it is what our autoinstrumentation supports.
		{
			Name:  envOtelLogsExporter,
			Value: "otlp",
		},
	}
}
