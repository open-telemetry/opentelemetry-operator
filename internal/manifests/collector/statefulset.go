// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package collector

import (
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/manifestutils"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
)

// StatefulSet builds the statefulset for the given instance.
func StatefulSet(params manifests.Params) (*appsv1.StatefulSet, error) {
	name := naming.Collector(params.OtelCol.Name)
	labels := manifestutils.Labels(params.OtelCol.ObjectMeta, name, params.OtelCol.Spec.Image, ComponentOpenTelemetryCollector, params.Config.LabelsFilter)

	annotations, err := manifestutils.Annotations(params.OtelCol, params.Config.AnnotationsFilter)
	if err != nil {
		return nil, err
	}

	podAnnotations, err := manifestutils.PodAnnotations(params.OtelCol, params.Config.AnnotationsFilter)
	if err != nil {
		return nil, err
	}

	serviceName := params.OtelCol.Spec.ServiceName
	if serviceName == "" {
		serviceName = naming.HeadlessService(params.OtelCol.Name)
	}

	podManagementPolicy := params.OtelCol.Spec.PodManagementPolicy
	if podManagementPolicy == "" {
		podManagementPolicy = appsv1.ParallelPodManagement
	}

	return &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:        name,
			Namespace:   params.OtelCol.Namespace,
			Labels:      labels,
			Annotations: annotations,
		},
		Spec: appsv1.StatefulSetSpec{
			ServiceName: serviceName,
			Selector: &metav1.LabelSelector{
				MatchLabels: manifestutils.SelectorLabels(params.OtelCol.ObjectMeta, ComponentOpenTelemetryCollector),
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels:      labels,
					Annotations: podAnnotations,
				},
				Spec: corev1.PodSpec{
					ServiceAccountName:            ServiceAccountName(params.OtelCol),
					AutomountServiceAccountToken:  params.OtelCol.Spec.AutomountServiceAccountToken,
					InitContainers:                params.OtelCol.Spec.InitContainers,
					Containers:                    append([]corev1.Container{Container(params.Config, params.Log, params.OtelCol, true, params.TargetAllocator)}, params.OtelCol.Spec.AdditionalContainers...),
					Volumes:                       Volumes(params.Config, params.OtelCol, params.TargetAllocator),
					DNSPolicy:                     manifestutils.GetDNSPolicy(params.OtelCol.Spec.HostNetwork, params.OtelCol.Spec.PodDNSConfig, params.OtelCol.Spec.DNSPolicy),
					DNSConfig:                     &params.OtelCol.Spec.PodDNSConfig,
					HostNetwork:                   params.OtelCol.Spec.HostNetwork,
					HostPID:                       params.OtelCol.Spec.HostPID,
					HostUsers:                     params.OtelCol.Spec.HostUsers,
					HostAliases:                   params.OtelCol.Spec.HostAliases,
					ShareProcessNamespace:         &params.OtelCol.Spec.ShareProcessNamespace,
					ImagePullSecrets:              params.OtelCol.Spec.ImagePullSecrets,
					EnableServiceLinks:            params.OtelCol.Spec.EnableServiceLinks,
					Tolerations:                   params.OtelCol.Spec.Tolerations,
					NodeSelector:                  params.OtelCol.Spec.NodeSelector,
					SecurityContext:               params.OtelCol.Spec.PodSecurityContext,
					PriorityClassName:             params.OtelCol.Spec.PriorityClassName,
					Affinity:                      params.OtelCol.Spec.Affinity,
					TopologySpreadConstraints:     params.OtelCol.Spec.TopologySpreadConstraints,
					TerminationGracePeriodSeconds: params.OtelCol.Spec.TerminationGracePeriodSeconds,
				},
			},
			Replicas:                             manifestutils.GetDesiredReplicas(params.OtelCol),
			RevisionHistoryLimit:                 params.OtelCol.Spec.RevisionHistoryLimit,
			PodManagementPolicy:                  podManagementPolicy,
			VolumeClaimTemplates:                 VolumeClaimTemplates(params.OtelCol),
			PersistentVolumeClaimRetentionPolicy: params.OtelCol.Spec.PersistentVolumeClaimRetentionPolicy,
		},
	}, nil
}
