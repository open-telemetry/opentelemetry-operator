// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package opampbridge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
)

func bridgeWithAttestation(attestation *v1alpha1.OpAMPBridgeMessageAttestation) v1alpha1.OpAMPBridge {
	return v1alpha1.OpAMPBridge{
		ObjectMeta: metav1.ObjectMeta{Name: "my-instance", Namespace: "my-namespace"},
		Spec: v1alpha1.OpAMPBridgeSpec{
			Endpoint:           "wss://opamp-server:4320/v1/opamp",
			Capabilities:       map[v1alpha1.OpAMPBridgeCapability]bool{v1alpha1.OpAMPBridgeCapabilityReportsHealth: true},
			MessageAttestation: attestation,
		},
	}
}

func TestTrustAnchorVolume(t *testing.T) {
	tests := []struct {
		name        string
		attestation *v1alpha1.OpAMPBridgeMessageAttestation
		want        *corev1.Volume
	}{
		{name: "not set"},
		{name: "tofu has no operator volume", attestation: &v1alpha1.OpAMPBridgeMessageAttestation{TOFU: &v1alpha1.OpAMPBridgeTOFU{AnchorFile: "/data/anchor.pem"}}},
		{
			name: "secret with default key",
			attestation: &v1alpha1.OpAMPBridgeMessageAttestation{TrustAnchor: &v1beta1.CAReference{
				Secret: &v1beta1.SecretKeySelector{Name: "opamp-ca"},
			}},
			want: &corev1.Volume{
				Name: naming.OpAMPBridgeTrustAnchorVolume(),
				VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
					SecretName: "opamp-ca",
					Items:      []corev1.KeyToPath{{Key: "ca.crt", Path: TrustAnchorFileName}},
				}},
			},
		},
		{
			name: "config map with custom key",
			attestation: &v1alpha1.OpAMPBridgeMessageAttestation{TrustAnchor: &v1beta1.CAReference{
				ConfigMap: &v1beta1.ConfigMapKeySelector{Name: "opamp-ca", Key: "root.pem"},
			}},
			want: &corev1.Volume{
				Name: naming.OpAMPBridgeTrustAnchorVolume(),
				VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{Name: "opamp-ca"},
					Items:                []corev1.KeyToPath{{Key: "root.pem", Path: TrustAnchorFileName}},
				}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, trustAnchorVolume(bridgeWithAttestation(tt.attestation)))
		})
	}
}

func TestVolumesAndContainerWithTrustAnchor(t *testing.T) {
	bridge := bridgeWithAttestation(&v1alpha1.OpAMPBridgeMessageAttestation{TrustAnchor: &v1beta1.CAReference{
		Secret: &v1beta1.SecretKeySelector{Name: "opamp-ca"},
	}})
	cfg := config.New()

	volumes := Volumes(cfg, bridge)
	require.Len(t, volumes, 2)
	assert.Equal(t, naming.OpAMPBridgeTrustAnchorVolume(), volumes[1].Name)

	container := Container(cfg, logger, bridge)
	require.Len(t, container.VolumeMounts, 2)
	assert.Equal(t, corev1.VolumeMount{
		Name:      naming.OpAMPBridgeTrustAnchorVolume(),
		MountPath: TrustAnchorMountPath,
		ReadOnly:  true,
	}, container.VolumeMounts[1])
}

func TestConfigMapWithMessageAttestation(t *testing.T) {
	tests := []struct {
		name        string
		attestation *v1alpha1.OpAMPBridgeMessageAttestation
		want        string
	}{
		{
			name: "trust anchor",
			attestation: &v1alpha1.OpAMPBridgeMessageAttestation{TrustAnchor: &v1beta1.CAReference{
				Secret: &v1beta1.SecretKeySelector{Name: "opamp-ca"},
			}},
			want: `capabilities:
  ReportsHealth: true
endpoint: wss://opamp-server:4320/v1/opamp
messageAttestation:
  trustAnchorFile: /etc/opamp-bridge/trust-anchor/ca.crt
name: my-instance
`,
		},
		{
			name:        "tofu",
			attestation: &v1alpha1.OpAMPBridgeMessageAttestation{TOFU: &v1alpha1.OpAMPBridgeTOFU{AnchorFile: "/data/anchor.pem"}},
			want: `capabilities:
  ReportsHealth: true
endpoint: wss://opamp-server:4320/v1/opamp
messageAttestation:
  tofu:
    anchorFile: /data/anchor.pem
name: my-instance
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual, err := ConfigMap(manifests.Params{Config: config.New(), OpAMPBridge: bridgeWithAttestation(tt.attestation), Log: logger})
			require.NoError(t, err)
			assert.Equal(t, tt.want, actual.Data[OpAMPBridgeFilename])
		})
	}
}
