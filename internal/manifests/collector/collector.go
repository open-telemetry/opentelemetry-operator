// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package collector

import (
	"errors"
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
)

const (
	ComponentOpenTelemetryCollector = "opentelemetry-collector"
)

// Build creates the manifest for the collector resource.
func Build(params manifests.Params) ([]client.Object, error) {
	var resourceManifests []client.Object
	var manifestFactories []manifests.K8sManifestFactory[manifests.Params]
	switch params.OtelCol.Spec.Mode {
	case v1beta1.ModeDeployment:
		manifestFactories = append(manifestFactories, manifests.Factory(Deployment))
		manifestFactories = append(manifestFactories, manifests.Factory(PodDisruptionBudget))
	case v1beta1.ModeStatefulSet:
		manifestFactories = append(manifestFactories, manifests.Factory(StatefulSet))
		manifestFactories = append(manifestFactories, manifests.Factory(PodDisruptionBudget))
	case v1beta1.ModeDaemonSet:
		manifestFactories = append(manifestFactories, manifests.Factory(DaemonSet))
	case v1beta1.ModeSidecar:
		params.Log.V(5).Info("not building sidecar...")
	}
	manifestFactories = append(manifestFactories, []manifests.K8sManifestFactory[manifests.Params]{
		manifests.Factory(ConfigMap),
		manifests.Factory(ServiceAccount),
	}...)

	// Services, ingress, network policies, and autoscalers only make sense when
	// the operator controls the collector Pod. In sidecar mode the Pod is owned
	// by the user's workload, so these resources are not provisioned.
	if params.OtelCol.Spec.Mode != v1beta1.ModeSidecar {
		manifestFactories = append(manifestFactories, []manifests.K8sManifestFactory[manifests.Params]{
			manifests.Factory(HorizontalPodAutoscaler),
			manifests.Factory(Service),
			manifests.Factory(HeadlessService),
			manifests.Factory(MonitoringService),
			manifests.Factory(ExtensionService),
			manifests.Factory(Ingress),
			manifests.Factory(NetworkPolicy),
		}...)
	}

	manifestFactories = append(manifestFactories, manifests.Factory(TargetAllocator))

	if params.OtelCol.Spec.Observability.Metrics.EnableMetrics {
		if params.OtelCol.Spec.Mode == v1beta1.ModeSidecar {
			manifestFactories = append(manifestFactories, manifests.Factory(PodMonitor))
		} else {
			manifestFactories = append(manifestFactories, manifests.Factory(ServiceMonitor), manifests.Factory(ServiceMonitorMonitoring))
		}
	}

	if params.Config.Internal.CreateClusterRBACPermissions == rbac.Available {
		manifestFactories = append(manifestFactories,
			manifests.Factory(ClusterRole),
			manifests.Factory(ClusterRoleBinding),
		)
	}

	for _, factory := range manifestFactories {
		res, err := factory(params)
		if err != nil {
			return nil, err
		} else if manifests.ObjectIsNotNil(res) {
			resourceManifests = append(resourceManifests, res)
		}
	}

	if params.Config.Internal.CreateNamespacedRBACPermissions == rbac.Available {
		roles, err := Roles(params)
		if err != nil {
			return nil, err
		}
		for _, role := range roles {
			resourceManifests = append(resourceManifests, role)
		}

		roleBindings, err := RoleBindings(params)
		if err != nil {
			return nil, err
		}
		for _, rb := range roleBindings {
			resourceManifests = append(resourceManifests, rb)
		}
	}

	if needsCheckSaPermissions(params) {
		warnings, err := CheckRbacRules(params, params.OtelCol.Spec.ServiceAccount)
		if err != nil {
			return nil, fmt.Errorf("error checking RBAC rules for serviceAccount %s: %w", params.OtelCol.Spec.ServiceAccount, err)
		}

		var w []error
		for _, warning := range warnings {
			w = append(w, fmt.Errorf("RBAC rules are missing: %s", warning))
		}
		return nil, errors.Join(w...)
	}

	routes, err := Routes(params)
	if err != nil {
		return nil, err
	}
	// NOTE: we cannot just unpack the slice, the type checker doesn't coerce the type correctly.
	for _, route := range routes {
		resourceManifests = append(resourceManifests, route)
	}

	httpRoutes, err := HTTPRoutes(params)
	if err != nil {
		return nil, err
	}
	for _, httpRoute := range httpRoutes {
		resourceManifests = append(resourceManifests, httpRoute)
	}

	// Reconciliation has no requesting user, so automatic RBAC is limited to what an authorized
	// admission approved or the ServiceAccount already holds.
	return authorizeRBACManifests(params, resourceManifests)
}

func needsCheckSaPermissions(params manifests.Params) bool {
	return params.ErrorAsWarning &&
		params.Config.Internal.CreateClusterRBACPermissions == rbac.NotAvailable &&
		params.Reviewer != nil &&
		params.OtelCol.Spec.ServiceAccount != ""
}
