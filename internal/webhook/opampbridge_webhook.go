// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
)

var (
	_ admission.Validator[*v1alpha1.OpAMPBridge] = &OpAMPBridgeWebhook{}
	_ admission.Defaulter[*v1alpha1.OpAMPBridge] = &OpAMPBridgeWebhook{}
)

//+kubebuilder:webhook:path=/mutate-opentelemetry-io-v1alpha1-opampbridge,mutating=true,failurePolicy=fail,sideEffects=None,groups=opentelemetry.io,resources=opampbridges,verbs=create;update,versions=v1alpha1,name=mopampbridge.kb.io,admissionReviewVersions=v1
//+kubebuilder:webhook:path=/validate-opentelemetry-io-v1alpha1-opampbridge,mutating=false,failurePolicy=fail,sideEffects=None,groups=opentelemetry.io,resources=opampbridges,verbs=create;update,versions=v1alpha1,name=vopampbridgecreateupdate.kb.io,admissionReviewVersions=v1
//+kubebuilder:webhook:path=/validate-opentelemetry-io-v1alpha1-opampbridge,mutating=false,failurePolicy=ignore,sideEffects=None,groups=opentelemetry.io,resources=opampbridges,verbs=delete,versions=v1alpha1,name=vopampbridgedelete.kb.io,admissionReviewVersions=v1
//+kubebuilder:object:generate=false

type OpAMPBridgeWebhook struct {
	logger logr.Logger
	cfg    config.Config
	scheme *runtime.Scheme
}

func (o *OpAMPBridgeWebhook) Default(_ context.Context, opampBridge *v1alpha1.OpAMPBridge) error {
	return o.defaulter(opampBridge)
}

func (o *OpAMPBridgeWebhook) ValidateCreate(_ context.Context, opampBridge *v1alpha1.OpAMPBridge) (admission.Warnings, error) {
	return o.validate(opampBridge)
}

func (o *OpAMPBridgeWebhook) ValidateUpdate(_ context.Context, _, opampBridge *v1alpha1.OpAMPBridge) (admission.Warnings, error) {
	return o.validate(opampBridge)
}

func (o *OpAMPBridgeWebhook) ValidateDelete(_ context.Context, opampBridge *v1alpha1.OpAMPBridge) (admission.Warnings, error) {
	return o.validate(opampBridge)
}

func (*OpAMPBridgeWebhook) defaulter(r *v1alpha1.OpAMPBridge) error {
	if len(r.Spec.UpgradeStrategy) == 0 {
		r.Spec.UpgradeStrategy = v1alpha1.UpgradeStrategyAutomatic
	}

	if r.Labels == nil {
		r.Labels = map[string]string{}
	}
	one := int32(1)
	if r.Spec.Replicas == nil {
		r.Spec.Replicas = &one
	}

	// ReportsStatus Capability must be set
	if r.Spec.Capabilities == nil {
		r.Spec.Capabilities = make(map[v1alpha1.OpAMPBridgeCapability]bool)
	}
	enabled, found := r.Spec.Capabilities[v1alpha1.OpAMPBridgeCapabilityReportsStatus]
	if !enabled || !found {
		r.Spec.Capabilities[v1alpha1.OpAMPBridgeCapabilityReportsStatus] = true
	}
	return nil
}

func (*OpAMPBridgeWebhook) validate(r *v1alpha1.OpAMPBridge) (admission.Warnings, error) {
	warnings := admission.Warnings{}

	// validate OpAMP server endpoint
	if strings.TrimSpace(r.Spec.Endpoint) == "" {
		return warnings, errors.New("the OpAMP server endpoint is not specified")
	}

	if r.Spec.TLS != nil && r.Spec.TLS.Insecure && r.Spec.TLS.InsecureSkipVerify {
		return warnings, errors.New("tls.insecure and tls.insecure_skip_verify cannot both be true")
	}

	// validate OpAMPBridge capabilities
	if len(r.Spec.Capabilities) == 0 {
		return warnings, errors.New("the capabilities supported by OpAMP Bridge are not specified")
	}

	for _, capability := range managedOpAMPBridgeCapabilities {
		if r.Spec.Capabilities[capability] {
			return warnings, fmt.Errorf("capability %q cannot be enabled in capabilities; use messageAttestation instead", capability)
		}
	}

	if err := validateOpAMPBridgeMessageAttestation(r.Spec); err != nil {
		return warnings, err
	}

	// validate port config
	for _, p := range r.Spec.Ports {
		nameErrs := validation.IsValidPortName(p.Name)
		numErrs := validation.IsValidPortNum(int(p.Port))
		if len(nameErrs) > 0 || len(numErrs) > 0 {
			return warnings, fmt.Errorf("the OpAMPBridge Spec Ports configuration is incorrect, port name '%s' errors: %s, num '%d' errors: %s",
				p.Name, nameErrs, p.Port, numErrs)
		}
	}

	// check for maximum replica count
	if r.Spec.Replicas != nil && *r.Spec.Replicas > 1 {
		return warnings, errors.New("replica count must not be greater than 1")
	}
	return warnings, nil
}

func SetupOpAMPBridgeWebhook(mgr ctrl.Manager, cfg config.Config) error {
	webhook := &OpAMPBridgeWebhook{
		logger: mgr.GetLogger().WithValues("handler", "OpAMPBridgeWebhook"),
		scheme: mgr.GetScheme(),
		cfg:    cfg,
	}
	return ctrl.NewWebhookManagedBy(mgr, &v1alpha1.OpAMPBridge{}).
		WithValidator(webhook).
		WithDefaulter(webhook).
		Complete()
}

// managedOpAMPBridgeCapabilities are set from messageAttestation or by opamp-go, never from spec.capabilities.
var managedOpAMPBridgeCapabilities = []v1alpha1.OpAMPBridgeCapability{
	"RequiresPayloadTrustVerification",
	"AcceptsPayloadTrustAnchorTOFU",
}

func validateOpAMPBridgeMessageAttestation(spec v1alpha1.OpAMPBridgeSpec) error {
	attestation := spec.MessageAttestation
	if attestation == nil {
		return nil
	}
	if (attestation.TrustAnchor != nil) == (attestation.TOFU != nil) {
		return errors.New("messageAttestation must set exactly one of trustAnchor or tofu")
	}
	if attestation.TrustAnchor != nil {
		if (attestation.TrustAnchor.Secret != nil) == (attestation.TrustAnchor.ConfigMap != nil) {
			return errors.New("messageAttestation.trustAnchor must set exactly one of secret or configMap")
		}
		return nil
	}
	return validateTOFUAnchorFile(attestation.TOFU.AnchorFile, spec.Volumes, spec.VolumeMounts)
}

// validateTOFUAnchorFile checks that the anchor file is on a mounted, writable volume that keeps data across pod restarts.
func validateTOFUAnchorFile(anchorFile string, volumes []corev1.Volume, mounts []corev1.VolumeMount) error {
	if !path.IsAbs(anchorFile) {
		return errors.New("messageAttestation.tofu.anchorFile must be an absolute path")
	}
	anchorFile = path.Clean(anchorFile)
	var anchorMount *corev1.VolumeMount
	longestMountPath := ""
	for i := range mounts {
		mountPath := path.Clean(mounts[i].MountPath)
		prefix := mountPath
		if prefix != "/" {
			prefix += "/"
		}
		if strings.HasPrefix(anchorFile, prefix) && len(mountPath) > len(longestMountPath) {
			anchorMount = &mounts[i]
			longestMountPath = mountPath
		}
	}
	if anchorMount == nil {
		return errors.New("messageAttestation.tofu.anchorFile must be on a volume mounted with spec.volumeMounts")
	}
	if anchorMount.ReadOnly {
		return fmt.Errorf("messageAttestation.tofu.anchorFile is on read-only volume mount %q", anchorMount.Name)
	}
	for _, volume := range volumes {
		if volume.Name != anchorMount.Name {
			continue
		}
		if sourceType := podLifetimeVolumeSourceType(volume.VolumeSource); sourceType != "" {
			return fmt.Errorf("messageAttestation.tofu.anchorFile is on %s volume %q, which loses the anchor when the pod restarts", sourceType, volume.Name)
		}
		if sourceType := readOnlyVolumeSourceType(volume.VolumeSource); sourceType != "" {
			return fmt.Errorf("messageAttestation.tofu.anchorFile is on %s volume %q, which is read-only", sourceType, volume.Name)
		}
		return nil
	}
	return fmt.Errorf("messageAttestation.tofu.anchorFile is on volume mount %q, which has no matching volume in spec.volumes", anchorMount.Name)
}

// podLifetimeVolumeSourceType returns the type of a volume source whose data is deleted with the pod, or "".
func podLifetimeVolumeSourceType(source corev1.VolumeSource) string {
	switch {
	case source.EmptyDir != nil:
		return "emptyDir"
	case source.Ephemeral != nil:
		return "ephemeral"
	}
	return ""
}

// readOnlyVolumeSourceType returns the type of a volume source that the kubelet always mounts read-only, or "".
func readOnlyVolumeSourceType(source corev1.VolumeSource) string {
	switch {
	case source.ConfigMap != nil:
		return "configMap"
	case source.Secret != nil:
		return "secret"
	case source.Projected != nil:
		return "projected"
	case source.DownwardAPI != nil:
		return "downwardAPI"
	}
	return ""
}
