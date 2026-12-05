// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package collector

import (
	"maps"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/manifestutils"
)

// TargetAllocator builds the TargetAllocator CR for the given instance.
func TargetAllocator(params manifests.Params) (*v1alpha1.TargetAllocator, error) {
	taSpec := params.OtelCol.Spec.TargetAllocator
	if !taSpec.Enabled {
		return nil, nil
	}
	filterStrategy := taSpec.FilterStrategy

	// setting all the labels normally here leads to some undesirable results, like the name label being wrong
	// instead, only set managed-by and leave everything else as-is
	labels := maps.Clone(params.OtelCol.Labels)
	if labels == nil {
		labels = make(map[string]string, 1)
	}
	labels["app.kubernetes.io/managed-by"] = "opentelemetry-operator"

	annotations, err := manifestutils.Annotations(params.OtelCol, params.Config.AnnotationsFilter)
	if err != nil {
		return nil, err
	}

	return &v1alpha1.TargetAllocator{
		ObjectMeta: metav1.ObjectMeta{
			Name:        params.OtelCol.Name,
			Namespace:   params.OtelCol.Namespace,
			Annotations: annotations,
			Labels:      labels,
		},
		Spec: v1alpha1.TargetAllocatorSpec{
			NetworkPolicy: v1beta1.NetworkPolicy{
				Enabled: params.OtelCol.Spec.NetworkPolicy.Enabled,
			},
			OpenTelemetryCommonFields: v1beta1.OpenTelemetryCommonFields{
				Replicas:                  taSpec.Replicas,
				RevisionHistoryLimit:      taSpec.RevisionHistoryLimit,
				NodeSelector:              taSpec.NodeSelector,
				Resources:                 taSpec.Resources,
				ServiceAccount:            taSpec.ServiceAccount,
				Image:                     taSpec.Image,
				Affinity:                  taSpec.Affinity,
				SecurityContext:           taSpec.SecurityContext,
				PodSecurityContext:        taSpec.PodSecurityContext,
				TopologySpreadConstraints: taSpec.TopologySpreadConstraints,
				Tolerations:               taSpec.Tolerations,
				Env:                       taSpec.Env,
				PodAnnotations:            params.OtelCol.Spec.PodAnnotations,
				ImagePullSecrets:          params.OtelCol.Spec.ImagePullSecrets,
				PodDisruptionBudget:       taSpec.PodDisruptionBudget,
			},
			AllocationStrategy:           taSpec.AllocationStrategy,
			FilterStrategy:               &filterStrategy,
			PrometheusCR:                 taSpec.PrometheusCR,
			Observability:                taSpec.Observability,
			AllowInsecureAuthSecrets:     taSpec.AllowInsecureAuthSecrets,
			CollectorNotReadyGracePeriod: taSpec.CollectorNotReadyGracePeriod,
			Mtls:                         taSpec.Mtls,
			PrometheusReceiverID:         taSpec.PrometheusReceiverID,
			Telemetry:                    taSpec.Telemetry,
		},
	}, nil
}
