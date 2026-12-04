// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package targetallocator

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/manifestutils"
	"github.com/open-telemetry/opentelemetry-operator/internal/naming"
)

func Service(params Params) *corev1.Service {
	name := naming.TAService(params.TargetAllocator.Name)
	labels := manifestutils.Labels(params.TargetAllocator.ObjectMeta, name, params.TargetAllocator.Spec.Image, ComponentOpenTelemetryTargetAllocator, nil)
	selector := manifestutils.TASelectorLabels(params.TargetAllocator, ComponentOpenTelemetryTargetAllocator)

	ports := make([]corev1.ServicePort, 0)
	ports = append(ports, corev1.ServicePort{
		Name:       "targetallocation",
		Port:       80,
		TargetPort: intstr.FromString("http"),
	})

	if manifestutils.IsTAMTLSEnabled(params.TargetAllocator.Spec.Mtls) {
		ports = append(ports, corev1.ServicePort{
			Name:       "targetallocation-https",
			Port:       443,
			TargetPort: intstr.FromString("https"),
		})
	}

	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:        naming.TAService(params.TargetAllocator.Name),
			Namespace:   params.TargetAllocator.Namespace,
			Labels:      labels,
			Annotations: ResourceAnnotations(params.TargetAllocator, params.Config.AnnotationsFilter),
		},
		Spec: corev1.ServiceSpec{
			Selector:              selector,
			Ports:                 ports,
			IPFamilies:            params.TargetAllocator.Spec.IpFamilies,
			IPFamilyPolicy:        params.TargetAllocator.Spec.IpFamilyPolicy,
			TrafficDistribution:   params.TargetAllocator.Spec.TrafficDistribution,
			InternalTrafficPolicy: params.TargetAllocator.Spec.InternalTrafficPolicy,
			SessionAffinity:       sessionAffinity(params),
			SessionAffinityConfig: params.TargetAllocator.Spec.SessionAffinityConfig,
		},
	}
}

func sessionAffinity(params Params) corev1.ServiceAffinity {
	if params.TargetAllocator.Spec.SessionAffinity != nil {
		return *params.TargetAllocator.Spec.SessionAffinity
	}
	return ""
}
