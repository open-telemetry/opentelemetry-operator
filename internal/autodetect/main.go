// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

// Package autodetect is for auto-detecting traits from the environment (platform, APIs, ...).
package autodetect

import (
	"context"
	"fmt"
	"slices"

	"github.com/go-logr/logr"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/version"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/rest"

	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/certmanager"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/collector"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/fips"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/gatewayapi"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/k8s"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/opampbridge"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/openshift"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/prometheus"
	autoRBAC "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/targetallocator"
	autoVAP "github.com/open-telemetry/opentelemetry-operator/internal/autodetect/vap"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
)

var _ AutoDetect = (*autoDetect)(nil)

// AutoDetect provides an assortment of routines that auto-detect traits based on the runtime.
type AutoDetect interface {
	OpenShiftRoutesAvailability() (openshift.RoutesAvailability, error)
	PrometheusCRsAvailability() (prometheus.Availability, error)
	ClusterRBACPermissions(ctx context.Context) (autoRBAC.Availability, error)
	NamespacedRBACPermissions(ctx context.Context) (autoRBAC.Availability, error)
	CertManagerAvailability(ctx context.Context) (certmanager.Availability, error)
	TargetAllocatorAvailability() (targetallocator.Availability, error)
	CollectorAvailability() (collector.Availability, error)
	OpAmpBridgeAvailablity() (opampbridge.Availability, error)
	FIPSEnabled(ctx context.Context) bool
	NativeSidecarSupport() (bool, error)
	GatewayAPIsAvailability() (gatewayapi.ApiAvailability, error)
	VAPAvailability() (autoVAP.Availability, error)
}

type k8sVersionDiscovery interface {
	GetKubernetesVersion() (*version.Version, error)
}

type autoDetect struct {
	dcl         discovery.DiscoveryInterface
	reviewer    *rbac.Reviewer
	k8sDetector k8sVersionDiscovery
}

// New creates a new auto-detection worker, using the given client when talking to the current cluster.
func New(restConfig *rest.Config, reviewer *rbac.Reviewer) (AutoDetect, error) {
	dcl, err := discovery.NewDiscoveryClientForConfig(restConfig)
	if err != nil {
		// it's pretty much impossible to get into this problem, as most of the
		// code branches from the previous call just won't fail at all,
		// but let's handle this error anyway...
		return nil, err
	}

	return &autoDetect{
		dcl:         dcl,
		reviewer:    reviewer,
		k8sDetector: k8s.NewDetector(dcl),
	}, nil
}

// PrometheusCRsAvailability checks if Prometheus CRDs are available.
func (a *autoDetect) PrometheusCRsAvailability() (prometheus.Availability, error) {
	apiList, err := a.dcl.ServerGroups()
	if err != nil {
		return prometheus.NotAvailable, err
	}

	foundServiceMonitor := false
	foundPodMonitor := false
	apiGroups := apiList.Groups
	for i := range apiGroups {
		if apiGroups[i].Name == "monitoring.coreos.com" {
			for _, version := range apiGroups[i].Versions {
				resources, err := a.dcl.ServerResourcesForGroupVersion(version.GroupVersion)
				if err != nil {
					return prometheus.NotAvailable, err
				}

				for _, resource := range resources.APIResources {
					switch resource.Kind {
					case "ServiceMonitor":
						foundServiceMonitor = true
					case "PodMonitor":
						foundPodMonitor = true
					}
				}
			}
		}
	}

	if foundServiceMonitor && foundPodMonitor {
		return prometheus.Available, nil
	}

	return prometheus.NotAvailable, nil
}

// OpenShiftRoutesAvailability checks if OpenShift Route are available.
func (a *autoDetect) OpenShiftRoutesAvailability() (openshift.RoutesAvailability, error) {
	apiList, err := a.dcl.ServerGroups()
	if err != nil {
		return openshift.RoutesNotAvailable, err
	}

	apiGroups := apiList.Groups
	for i := range apiGroups {
		if apiGroups[i].Name == "route.openshift.io" {
			return openshift.RoutesAvailable, nil
		}
	}

	return openshift.RoutesNotAvailable, nil
}

func (a *autoDetect) ClusterRBACPermissions(ctx context.Context) (autoRBAC.Availability, error) {
	w, err := autoRBAC.CheckClusterRBACPermissions(ctx, a.reviewer)
	if err != nil {
		return autoRBAC.NotAvailable, err
	}
	if w != nil {
		return autoRBAC.NotAvailable, fmt.Errorf("missing permissions: %s", w)
	}

	return autoRBAC.Available, nil
}

func (a *autoDetect) NamespacedRBACPermissions(ctx context.Context) (autoRBAC.Availability, error) {
	w, err := autoRBAC.CheckNamespacedRBACPermissions(ctx, a.reviewer)
	if err != nil {
		return autoRBAC.NotAvailable, err
	}
	if w != nil {
		return autoRBAC.NotAvailable, fmt.Errorf("missing permissions: %s", w)
	}

	return autoRBAC.Available, nil
}

func (a *autoDetect) CertManagerAvailability(ctx context.Context) (certmanager.Availability, error) {
	apiList, err := discovery.ToDiscoveryInterfaceWithContext(a.dcl).ServerGroupsWithContext(ctx)
	if err != nil {
		return certmanager.NotAvailable, err
	}

	apiGroups := apiList.Groups
	certManagerFound := false
	for i := range apiGroups {
		if apiGroups[i].Name == "cert-manager.io" {
			certManagerFound = true
			break
		}
	}

	if !certManagerFound {
		return certmanager.NotAvailable, nil
	}

	w, err := certmanager.CheckCertManagerPermissions(ctx, a.reviewer)
	if err != nil {
		return certmanager.NotAvailable, err
	}
	if w != nil {
		return certmanager.NotAvailable, fmt.Errorf("%w: %s", certmanager.ErrMissingPermissions, w)
	}

	return certmanager.Available, nil
}

// TargetAllocatorAvailability checks if TargetAllocator CR are available.
func (a *autoDetect) TargetAllocatorAvailability() (targetallocator.Availability, error) {
	apiList, err := a.dcl.ServerGroups()
	if err != nil {
		return targetallocator.NotAvailable, err
	}

	apiGroups := apiList.Groups
	otelGroupIndex := slices.IndexFunc(apiGroups, func(group metav1.APIGroup) bool {
		return group.Name == "opentelemetry.io"
	})
	if otelGroupIndex == -1 {
		return targetallocator.NotAvailable, nil
	}

	otelGroup := apiGroups[otelGroupIndex]
	for _, groupVersion := range otelGroup.Versions {
		resourceList, err := a.dcl.ServerResourcesForGroupVersion(groupVersion.GroupVersion)
		if err != nil {
			return targetallocator.NotAvailable, err
		}
		targetAllocatorIndex := slices.IndexFunc(resourceList.APIResources, func(group metav1.APIResource) bool {
			return group.Kind == "TargetAllocator"
		})
		if targetAllocatorIndex >= 0 {
			return targetallocator.Available, nil
		}
	}

	return targetallocator.NotAvailable, nil
}

// CollectorAvailability checks if OpenTelemetryCollector CR are available.
func (a *autoDetect) CollectorAvailability() (collector.Availability, error) {
	apiList, err := a.dcl.ServerGroups()
	if err != nil {
		return collector.NotAvailable, err
	}

	apiGroups := apiList.Groups
	otelGroupIndex := slices.IndexFunc(apiGroups, func(group metav1.APIGroup) bool {
		return group.Name == "opentelemetry.io"
	})
	if otelGroupIndex == -1 {
		return collector.NotAvailable, nil
	}

	otelGroup := apiGroups[otelGroupIndex]
	for _, groupVersion := range otelGroup.Versions {
		resourceList, err := a.dcl.ServerResourcesForGroupVersion(groupVersion.GroupVersion)
		if err != nil {
			return collector.NotAvailable, err
		}
		collectorIndex := slices.IndexFunc(resourceList.APIResources, func(group metav1.APIResource) bool {
			return group.Kind == "OpenTelemetryCollector"
		})
		if collectorIndex >= 0 {
			return collector.Available, nil
		}
	}

	return collector.NotAvailable, nil
}

// OpAmpBridgeAvailablity checks if OpAMPBridge CR are available.
func (a *autoDetect) OpAmpBridgeAvailablity() (opampbridge.Availability, error) {
	apiList, err := a.dcl.ServerGroups()
	if err != nil {
		return opampbridge.NotAvailable, err
	}

	apiGroups := apiList.Groups
	otelGroupIndex := slices.IndexFunc(apiGroups, func(group metav1.APIGroup) bool {
		return group.Name == "opentelemetry.io"
	})
	if otelGroupIndex == -1 {
		return opampbridge.NotAvailable, nil
	}

	otelGroup := apiGroups[otelGroupIndex]
	for _, groupVersion := range otelGroup.Versions {
		resourceList, err := a.dcl.ServerResourcesForGroupVersion(groupVersion.GroupVersion)
		if err != nil {
			return opampbridge.NotAvailable, err
		}
		index := slices.IndexFunc(resourceList.APIResources, func(group metav1.APIResource) bool {
			return group.Kind == "OpAMPBridge"
		})
		if index >= 0 {
			return opampbridge.Available, nil
		}
	}

	return opampbridge.NotAvailable, nil
}

func (*autoDetect) FIPSEnabled(context.Context) bool {
	return fips.IsFipsEnabled()
}

// NativeSidecarSupport checks if native sidecars are available.
// This requires Kubernetes version >= 1.29 (when native sidecars became stable).
func (a *autoDetect) NativeSidecarSupport() (bool, error) {
	currentVersion, err := a.k8sDetector.GetKubernetesVersion()
	if err != nil {
		return false, err
	}

	minimumVersion := version.MustParseGeneric("1.29.0")
	return currentVersion.AtLeast(minimumVersion), nil
}

// GatewayAPIsAvailability checks if the Gateway API resources the operator
// uses are available. The group being served is not enough: a cluster may
// carry a partial bundle (for example only GatewayClass), and the operator
// creates and watches HTTPRoute from gateway.networking.k8s.io/v1, so that
// exact kind and version must be served.
func (a *autoDetect) GatewayAPIsAvailability() (gatewayapi.ApiAvailability, error) {
	apiList, err := a.dcl.ServerGroups()
	if err != nil {
		return gatewayapi.ApiNotAvailable, err
	}

	for _, group := range apiList.Groups {
		if group.Name != "gateway.networking.k8s.io" {
			continue
		}
		for _, version := range group.Versions {
			if version.GroupVersion != "gateway.networking.k8s.io/v1" {
				continue
			}
			resources, err := a.dcl.ServerResourcesForGroupVersion(version.GroupVersion)
			if err != nil {
				return gatewayapi.ApiNotAvailable, err
			}
			for _, resource := range resources.APIResources {
				if resource.Kind == "HTTPRoute" {
					return gatewayapi.ApiAvailable, nil
				}
			}
		}
	}

	return gatewayapi.ApiNotAvailable, nil
}

// VAPAvailability checks if ValidatingAdmissionPolicy (admissionregistration.k8s.io/v1) is available.
func (a *autoDetect) VAPAvailability() (autoVAP.Availability, error) {
	apiList, err := a.dcl.ServerGroups()
	if err != nil {
		return autoVAP.NotAvailable, err
	}

	for _, group := range apiList.Groups {
		if group.Name == "admissionregistration.k8s.io" {
			for _, version := range group.Versions {
				resources, err := a.dcl.ServerResourcesForGroupVersion(version.GroupVersion)
				if err != nil {
					continue
				}
				for _, resource := range resources.APIResources {
					if resource.Kind == "ValidatingAdmissionPolicy" {
						return autoVAP.Available, nil
					}
				}
			}
		}
	}

	return autoVAP.NotAvailable, nil
}

// ApplyAutoDetect attempts to automatically detect relevant information for this operator.
func ApplyAutoDetect(autoDetect AutoDetect, c *config.Config, logger logr.Logger) error {
	ora, err := autoDetect.OpenShiftRoutesAvailability()
	if err != nil {
		return err
	}
	c.OpenShiftRoutesAvailability = ora
	logger.Info("openshift routes detected", "availability", ora)

	pcrd, err := autoDetect.PrometheusCRsAvailability()
	if err != nil {
		return err
	}
	c.PrometheusCRAvailability = pcrd
	logger.Info("prometheus cr detected", "availability", pcrd)

	rAuto, err := autoDetect.ClusterRBACPermissions(context.Background())
	if err != nil {
		logger.Info("the cluster rbac permissions are not set for the operator", "reason", err)
	}
	c.Internal.CreateClusterRBACPermissions = rAuto
	logger.Info("create cluster rbac permissions detected", "availability", rAuto)

	nsRBAC, err := autoDetect.NamespacedRBACPermissions(context.Background())
	if err != nil {
		logger.V(2).Info("the namespaced rbac permissions are not set for the operator", "reason", err)
	}
	c.Internal.CreateNamespacedRBACPermissions = nsRBAC
	logger.Info("create namespaced rbac permissions detected", "availability", nsRBAC)

	cmAvl, err := autoDetect.CertManagerAvailability(context.Background())
	if err != nil {
		logger.Info("the cert manager crd and permissions are not set for the operator", "reason", err)
	}
	c.CertManagerAvailability = cmAvl
	logger.Info("the cert manager crd and permissions are set for the operator", "availability", cmAvl)

	taAvl, err := autoDetect.TargetAllocatorAvailability()
	if err != nil {
		return err
	}
	c.TargetAllocatorAvailability = taAvl
	logger.V(2).Info("determined TargetAllocator CRD availability", "availability", taAvl)

	coAvl, err := autoDetect.CollectorAvailability()
	if err != nil {
		return err
	}
	c.CollectorAvailability = coAvl
	logger.V(2).Info("determined Collector CRD availability", "availability", coAvl)

	opAvl, err := autoDetect.OpAmpBridgeAvailablity()
	if err != nil {
		return err
	}
	c.OpAmpBridgeAvailability = opAvl
	logger.Info("determined OpAmpBridge CRD availability", "availability", opAvl)

	nativeSidecarSupport, err := autoDetect.NativeSidecarSupport()
	if err != nil {
		logger.V(2).Info("failed to detect native sidecar support", "reason", err)
		return err
	}
	c.Internal.NativeSidecarSupport = nativeSidecarSupport
	logger.Info("determined native sidecar support", "availability", c.Internal.NativeSidecarSupport)

	gapiAvl, err := autoDetect.GatewayAPIsAvailability()
	if err != nil {
		return err
	}
	c.GatewayAPIsAvailability = gapiAvl
	logger.V(2).Info("determined Gateway API availability", "availability", gapiAvl)

	vapAvl, err := autoDetect.VAPAvailability()
	if err != nil {
		logger.V(2).Info("failed to detect ValidatingAdmissionPolicy availability", "reason", err)
	}
	c.VAPAvailability = vapAvl
	logger.V(2).Info("determined ValidatingAdmissionPolicy availability", "availability", vapAvl)

	return nil
}
