// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package opampbridge

import (
	"gopkg.in/yaml.v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/manifestutils"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
)

const (
	OpAMPBridgeFilename = "remoteconfiguration.yaml"
)

func ConfigMap(params manifests.Params) (*corev1.ConfigMap, error) {
	name := naming.OpAMPBridgeConfigMap(params.OpAMPBridge.Name)
	labels := manifestutils.Labels(params.OpAMPBridge.ObjectMeta, name, params.OpAMPBridge.Spec.Image, ComponentOpAMPBridge, []string{})

	config := make(map[any]any)

	if params.OpAMPBridge.Name != "" {
		config["name"] = params.OpAMPBridge.Name
	}

	if params.OpAMPBridge.Spec.Endpoint != "" {
		config["endpoint"] = params.OpAMPBridge.Spec.Endpoint
	}

	if params.OpAMPBridge.Spec.TLS != nil {
		config["tls"] = params.OpAMPBridge.Spec.TLS
	}

	if len(params.OpAMPBridge.Spec.Headers) > 0 {
		config["headers"] = params.OpAMPBridge.Spec.Headers
	}

	if params.OpAMPBridge.Spec.Proxy != nil {
		config["proxy"] = params.OpAMPBridge.Spec.Proxy
	}

	if attestation := messageAttestationConfig(params.OpAMPBridge.Spec.MessageAttestation); attestation != nil {
		config["messageAttestation"] = attestation
	}

	if params.OpAMPBridge.Spec.Capabilities != nil {
		config["capabilities"] = params.OpAMPBridge.Spec.Capabilities
	}

	if params.OpAMPBridge.Spec.ComponentsAllowed != nil {
		config["componentsAllowed"] = params.OpAMPBridge.Spec.ComponentsAllowed
	}

	if params.OpAMPBridge.Spec.Description != nil {
		config["description"] = map[string]any{
			"non_identifying_attributes": params.OpAMPBridge.Spec.Description.NonIdentifyingAttributes,
		}
	}

	configYAML, err := yaml.Marshal(config)
	if err != nil {
		return &corev1.ConfigMap{}, err
	}

	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   params.OpAMPBridge.Namespace,
			Labels:      labels,
			Annotations: params.OpAMPBridge.Annotations,
		},
		Data: map[string]string{
			OpAMPBridgeFilename: string(configYAML),
		},
	}, nil
}
