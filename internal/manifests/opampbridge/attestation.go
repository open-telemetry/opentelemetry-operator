// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package opampbridge

import (
	"path"

	corev1 "k8s.io/api/core/v1"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
)

const (
	// TrustAnchorMountPath is the directory of the message attestation trust anchor in the bridge container.
	TrustAnchorMountPath = "/etc/opamp-bridge/trust-anchor"
	// TrustAnchorFileName is the file name of the trust anchor in TrustAnchorMountPath.
	TrustAnchorFileName = "ca.crt"
	// defaultTrustAnchorKey is the Secret or ConfigMap key read when trustAnchor sets none.
	defaultTrustAnchorKey = "ca.crt"
)

// trustAnchorVolume returns the volume with the trust anchor, or nil when trustAnchor is not set.
func trustAnchorVolume(opampBridge v1alpha1.OpAMPBridge) *corev1.Volume {
	attestation := opampBridge.Spec.MessageAttestation
	if attestation == nil || attestation.TrustAnchor == nil {
		return nil
	}
	ref := attestation.TrustAnchor
	switch {
	case ref.Secret != nil:
		return &corev1.Volume{
			Name: naming.OpAMPBridgeTrustAnchorVolume(),
			VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{
				SecretName: ref.Secret.Name,
				Items:      []corev1.KeyToPath{{Key: trustAnchorKey(ref.Secret.Key), Path: TrustAnchorFileName}},
			}},
		}
	case ref.ConfigMap != nil:
		return &corev1.Volume{
			Name: naming.OpAMPBridgeTrustAnchorVolume(),
			VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: ref.ConfigMap.Name},
				Items:                []corev1.KeyToPath{{Key: trustAnchorKey(ref.ConfigMap.Key), Path: TrustAnchorFileName}},
			}},
		}
	}
	return nil
}

func trustAnchorKey(key string) string {
	if key == "" {
		return defaultTrustAnchorKey
	}
	return key
}

// messageAttestationConfig returns the messageAttestation section of the bridge config file.
func messageAttestationConfig(attestation *v1alpha1.OpAMPBridgeMessageAttestation) map[string]any {
	switch {
	case attestation == nil:
		return nil
	case attestation.TrustAnchor != nil:
		return map[string]any{"trustAnchorFile": path.Join(TrustAnchorMountPath, TrustAnchorFileName)}
	case attestation.TOFU != nil:
		return map[string]any{"tofu": map[string]any{"anchorFile": attestation.TOFU.AnchorFile}}
	}
	return nil
}
