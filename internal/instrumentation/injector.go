// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package instrumentation

import (
	corev1 "k8s.io/api/core/v1"
)

const (
	envLdPreload    = "LD_PRELOAD"
	injectorLibName = "libotelinject.so"
)

// addInjectorToLdPreload adds the opentelemetry-injector shared object at libPath to
// the LD_PRELOAD environment variable of the container.
func addInjectorToLdPreload(container *corev1.Container, libPath string) {
	if idx := getIndexOfEnv(container.Env, envLdPreload); idx > -1 {
		container.Env[idx].Value = container.Env[idx].Value + ":" + libPath
		return
	}
	container.Env = append(container.Env, corev1.EnvVar{
		Name:  envLdPreload,
		Value: libPath,
	})
}
