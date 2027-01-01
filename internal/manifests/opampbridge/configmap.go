// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package opampbridge

import (
	"gopkg.in/yaml.v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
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

	if params.OpAMPBridge.Spec.OAuth2 != nil {
		config["oauth2"] = oauth2Config(params.OpAMPBridge.Spec.OAuth2)
	}

	if params.OpAMPBridge.Spec.Proxy != nil {
		config["proxy"] = params.OpAMPBridge.Spec.Proxy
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

// oauth2Config writes durations as strings, since yaml.v2 writes metav1.Duration as a nested struct.
func oauth2Config(oauth2 *v1alpha1.OpAMPBridgeOAuth2Config) map[string]any {
	config := map[string]any{
		"clientSecretFile": oauth2.ClientSecretFile,
		"tokenUrl":         oauth2.TokenURL,
	}
	if oauth2.ClientID != "" {
		config["clientId"] = oauth2.ClientID
	}
	if oauth2.ClientIDFile != "" {
		config["clientIdFile"] = oauth2.ClientIDFile
	}
	if len(oauth2.Scopes) > 0 {
		config["scopes"] = oauth2.Scopes
	}
	if len(oauth2.EndpointParams) > 0 {
		config["endpointParams"] = oauth2.EndpointParams
	}
	if oauth2.Timeout != nil {
		config["timeout"] = oauth2.Timeout.Duration
	}
	if oauth2.ExpiryBuffer != nil {
		config["expiryBuffer"] = oauth2.ExpiryBuffer.Duration
	}
	return config
}
