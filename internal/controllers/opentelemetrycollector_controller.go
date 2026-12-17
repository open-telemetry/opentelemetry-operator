// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

// Package controllers contains the main controller, where the reconciliation starts.
package controllers

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/go-logr/logr"
	routev1 "github.com/openshift/api/route/v1"
	securityv1 "github.com/openshift/api/security/v1"
	"github.com/openshift/library-go/pkg/security/uid"
	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyV1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/cluster"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	gatewayv1 "sigs.k8s.io/gateway-api/apis/v1"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/gatewayapi"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/openshift"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/prometheus"
	"github.com/open-telemetry/opentelemetry-operator/internal/autodetect/rbac"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/collector"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/manifestutils"
	internalRbac "github.com/open-telemetry/opentelemetry-operator/internal/rbac"
	collectorStatus "github.com/open-telemetry/opentelemetry-operator/internal/status/collector"
	"github.com/open-telemetry/opentelemetry-operator/internal/version"
	"github.com/open-telemetry/opentelemetry-operator/pkg/collector/upgrade"
	"github.com/open-telemetry/opentelemetry-operator/pkg/constants"
)

const collectorOwnerKind = "OpenTelemetryCollector"

// unreferencedRBACTypes returns the RBAC object types that do not carry an
// owner reference and that the operator may manage: cluster-scoped objects
// (ClusterRole, ClusterRoleBinding) and namespace-scoped objects created in a
// different namespace than the collector CR (Role, RoleBinding for
// filter.namespace). These are cleaned up explicitly by the finalizer.
// A type the operator may not list is left out, and its kind is returned in
// skippedKinds: the cached client waits for its informer to sync, which never
// happens when the list is forbidden.
// See open-telemetry/opentelemetry-operator#6044.
func unreferencedRBACTypes(cfg config.Config) (objectTypes []client.Object, skippedKinds []string) {
	if cfg.Internal.CreateClusterRBACPermissions == rbac.Available {
		objectTypes = append(objectTypes, &rbacv1.ClusterRole{}, &rbacv1.ClusterRoleBinding{})
	} else {
		skippedKinds = append(skippedKinds, "ClusterRole", "ClusterRoleBinding")
	}
	if cfg.Internal.CreateNamespacedRBACPermissions == rbac.Available {
		objectTypes = append(objectTypes, &rbacv1.Role{}, &rbacv1.RoleBinding{})
	} else {
		skippedKinds = append(skippedKinds, "Role", "RoleBinding")
	}
	return objectTypes, skippedKinds
}

// OpenTelemetryCollectorReconciler reconciles a OpenTelemetryCollector object.
type OpenTelemetryCollectorReconciler struct {
	client.Client
	recorder       events.EventRecorder
	scheme         *runtime.Scheme
	log            logr.Logger
	config         config.Config
	reviewer       *internalRbac.Reviewer
	authzKeySource internalRbac.AuthorizationKeySource
	upgrade        *upgrade.VersionUpgrade
}

// Params is the set of options to build a new OpenTelemetryCollectorReconciler.
type Params struct {
	client.Client
	Recorder       events.EventRecorder
	Scheme         *runtime.Scheme
	Log            logr.Logger
	Config         config.Config
	Reviewer       *internalRbac.Reviewer
	AuthzKeySource internalRbac.AuthorizationKeySource
	Version        version.Version
}

func (r *OpenTelemetryCollectorReconciler) findOtelOwnedObjects(ctx context.Context, params manifests.Params) (map[types.UID]client.Object, error) {
	ownedObjects, err := findOwnedObjects(ctx, r, collectorOwnerKind, r.GetOwnedResourceTypes(), params.OtelCol.Namespace, params.OtelCol.Name)
	if err != nil {
		return nil, err
	}
	// save Collector ConfigMaps into a separate slice, we need to do additional filtering on them
	collectorConfigMaps := []*corev1.ConfigMap{}
	for _, object := range ownedObjects {
		if configMap, ok := object.(*corev1.ConfigMap); ok {
			collectorConfigMaps = append(collectorConfigMaps, configMap)
		}
	}
	// at this point we don't know if the most recent ConfigMap will still be the most recent after reconciliation, or
	// if a new one will be created. We keep one additional ConfigMap to account for this. The next reconciliation that
	// doesn't spawn a new ConfigMap will delete the extra one we kept here.
	configVersionsToKeep := max(params.OtelCol.Spec.ConfigVersions, 1) + 1
	configMapsToKeep := getCollectorConfigMapsToKeep(configVersionsToKeep, collectorConfigMaps)
	for _, configMap := range configMapsToKeep {
		delete(ownedObjects, configMap.GetUID())
	}

	return ownedObjects, nil
}

// findUnreferencedRBACObjects finds RBAC objects that do not carry an owner
// reference (cluster-scoped and cross-namespace namespace-scoped objects).
func (r *OpenTelemetryCollectorReconciler) findUnreferencedRBACObjects(ctx context.Context, params manifests.Params, objectTypes []client.Object) (map[types.UID]client.Object, error) {
	ownedObjects := map[types.UID]client.Object{}
	listOps := &client.ListOptions{
		LabelSelector: unreferencedRBACSelector(params),
	}
	for _, objectType := range objectTypes {
		objs, err := getList(ctx, r, objectType, listOps)
		if err != nil {
			return nil, err
		}
		maps.Copy(ownedObjects, objs)
	}
	return ownedObjects, nil
}

// unreferencedRBACSelector selects the RBAC objects created for the collector.
func unreferencedRBACSelector(params manifests.Params) labels.Selector {
	return labels.SelectorFromSet(manifestutils.SelectorLabels(params.OtelCol.ObjectMeta, collector.ComponentOpenTelemetryCollector))
}

// getCollectorConfigMapsToKeep gets ConfigMaps the controller would normally delete, but which we want to keep around
// anyway. This is part of a feature to keep around previous ConfigMap versions to make rollbacks easier.
// Fundamentally, this just sorts by time created and picks configVersionsToKeep latest ones.
func getCollectorConfigMapsToKeep(configVersionsToKeep int, configMaps []*corev1.ConfigMap) []*corev1.ConfigMap {
	configVersionsToKeep = max(1, configVersionsToKeep)
	slices.SortFunc(configMaps, func(i, j *corev1.ConfigMap) int {
		iTime := i.GetCreationTimestamp().Time
		jTime := j.GetCreationTimestamp().Time
		// sort the ConfigMaps newest to oldest
		if jTime.Before(iTime) {
			return -1
		}
		if jTime.After(iTime) {
			return 1
		}
		return 0
	})

	configMapsToKeep := min(configVersionsToKeep, len(configMaps))
	// return the first configVersionsToKeep items
	return configMaps[:configMapsToKeep]
}

func (r *OpenTelemetryCollectorReconciler) GetParams(ctx context.Context, instance v1beta1.OpenTelemetryCollector) (manifests.Params, error) {
	if r.config.OpenShiftRoutesAvailability == openshift.RoutesAvailable {
		r.defaultFSGroupOnOpenShift(ctx, &instance)
	}

	p := manifests.Params{
		Config:   r.config,
		Client:   r.Client,
		OtelCol:  instance,
		Log:      r.log,
		Scheme:   r.scheme,
		Recorder: r.recorder,
	}
	// A nil *Reviewer stored in the interface would not compare equal to nil.
	if r.reviewer != nil {
		p.Reviewer = r.reviewer
	}

	// generate the target allocator CR from the collector CR
	targetAllocator, err := r.getTargetAllocator(ctx, p)
	if err != nil {
		return p, err
	}
	p.TargetAllocator = targetAllocator
	return p, nil
}

// defaultFSGroupOnOpenShift sets podSecurityContext.fsGroup from the namespace's
// supplemental-groups or UID range annotation when running on OpenShift and no
// explicit fsGroup is configured.
//
// On OpenShift, the restricted SCC normally injects fsGroup from the namespace range,
// but more permissive SCCs (e.g. anyuid) do not. Explicitly setting fsGroup ensures
// PVC volumes are group-writable regardless of which SCC is selected.
//
// See: https://github.com/migtools/crane/blob/440432b/cmd/transfer-pvc/transfer-pvc.go#L554
func (r *OpenTelemetryCollectorReconciler) defaultFSGroupOnOpenShift(ctx context.Context, instance *v1beta1.OpenTelemetryCollector) {
	if instance.Spec.PodSecurityContext != nil && instance.Spec.PodSecurityContext.FSGroup != nil {
		return
	}

	ns := &corev1.Namespace{}
	if err := r.Get(ctx, types.NamespacedName{Name: instance.Namespace}, ns); err != nil {
		r.log.Info("unable to fetch namespace for fsGroup defaulting", "namespace", instance.Namespace, "error", err)
		return
	}

	rangeAnnotation := ns.Annotations[securityv1.SupplementalGroupsAnnotation]
	if rangeAnnotation == "" {
		rangeAnnotation = ns.Annotations[securityv1.UIDRangeAnnotation]
	}
	if rangeAnnotation == "" {
		return
	}

	block, err := uid.ParseBlock(rangeAnnotation)
	if err != nil {
		r.log.Info("unable to parse group range annotation", "annotation", rangeAnnotation, "error", err)
		return
	}

	fsGroup := int64(block.Start)
	if instance.Spec.PodSecurityContext == nil {
		instance.Spec.PodSecurityContext = &corev1.PodSecurityContext{}
	}
	instance.Spec.PodSecurityContext.FSGroup = &fsGroup
}

func (r *OpenTelemetryCollectorReconciler) getTargetAllocator(ctx context.Context, params manifests.Params) (*v1alpha1.TargetAllocator, error) {
	if taName, ok := params.OtelCol.GetLabels()[constants.LabelTargetAllocator]; ok {
		targetAllocator := &v1alpha1.TargetAllocator{}
		taKey := client.ObjectKey{Name: taName, Namespace: params.OtelCol.GetNamespace()}
		err := r.Get(ctx, taKey, targetAllocator)
		if err != nil {
			return nil, err
		}
		return targetAllocator, nil
	}
	return collector.TargetAllocator(params)
}

// NewReconciler creates a new reconciler for OpenTelemetryCollector objects.
func NewReconciler(p Params) *OpenTelemetryCollectorReconciler {
	up := &upgrade.VersionUpgrade{
		Client:   p.Client,
		Log:      p.Log.WithName("collector-upgrade"),
		Recorder: p.Recorder,
		Version:  p.Version,
	}

	r := &OpenTelemetryCollectorReconciler{
		Client:         p.Client,
		log:            p.Log,
		scheme:         p.Scheme,
		config:         p.Config,
		recorder:       p.Recorder,
		reviewer:       p.Reviewer,
		authzKeySource: p.AuthzKeySource,
		upgrade:        up,
	}
	return r
}

// +kubebuilder:rbac:groups="",resources=persistentvolumeclaims;persistentvolumes,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=configmaps;serviceaccounts;services,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch
// +kubebuilder:rbac:groups=apps,resources=daemonsets;deployments;statefulsets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=autoscaling,resources=horizontalpodautoscalers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=policy,resources=poddisruptionbudgets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=coordination.k8s.io,resources=leases,verbs=get;list;create;update
// +kubebuilder:rbac:groups=discovery.k8s.io,resources=endpointslices,verbs=get;list
// +kubebuilder:rbac:groups=monitoring.coreos.com,resources=servicemonitors;podmonitors,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=ingresses,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=gateway.networking.k8s.io,resources=httproutes,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=deployments/finalizers,verbs=get;watch;update;patch
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch
// +kubebuilder:rbac:groups=route.openshift.io,resources=routes;routes/custom-host,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=config.openshift.io,resources=infrastructures;infrastructures/status;apiservers,verbs=get;list;watch
// +kubebuilder:rbac:groups=opentelemetry.io,resources=opentelemetrycollectors,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups=opentelemetry.io,resources=opentelemetrycollectors/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=opentelemetry.io,resources=opentelemetrycollectors/finalizers,verbs=get;update;patch
// +kubebuilder:rbac:groups=opentelemetry.io,resources=targetallocators,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=opentelemetry.io,resources=targetallocators/finalizers,verbs=update
// +kubebuilder:rbac:urls=/version,verbs=get

// Reconcile the current state of an OpenTelemetry collector resource with the desired state.
func (r *OpenTelemetryCollectorReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	log := r.log.WithValues("opentelemetrycollector", req.NamespacedName)

	var instance v1beta1.OpenTelemetryCollector
	if err := r.Get(ctx, req.NamespacedName, &instance); err != nil {
		if !apierrors.IsNotFound(err) {
			log.Error(err, "unable to fetch OpenTelemetryCollector")
		}

		// we'll ignore not-found errors, since they can't be fixed by an immediate
		// requeue (we'll need to wait for a new notification), and we can get them
		// on deleted requests.
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	params, err := r.GetParams(ctx, instance)
	if err != nil {
		log.Error(err, "Failed to create manifest.Params")
		return collectorStatus.HandleReconcileStatus(ctx, log, params, instance, err)
	}

	// We have a deletion, short circuit and let the deletion happen
	// Remove finalizer if RBAC permission not available
	deletionTimestamp, err := removeFinalizer(ctx, r, params, &instance)
	if err != nil || deletionTimestamp != nil {
		return ctrl.Result{}, err
	}

	if instance.Spec.ManagementState == v1beta1.ManagementStateUnmanaged {
		log.Info("Skipping reconciliation for unmanaged OpenTelemetryCollector resource", "name", req.String())
		// Stop requeueing for unmanaged OpenTelemetryCollector custom resources
		return ctrl.Result{}, nil
	}

	if r.upgrade.NeedsUpgrade(instance) {
		err = r.upgrade.Upgrade(ctx, instance)
		if err != nil {
			return ctrl.Result{}, err
		}
		// if the OpenTelemetryCollector CR was upgraded (modified), return here and re-queue the reconcile event.
		return ctrl.Result{RequeueAfter: 1 * time.Second}, nil
	}

	// Add finalizer for this CR
	if maybeAddFinalizer(params, &instance) {
		err = r.Update(ctx, &instance)
		if err != nil {
			return ctrl.Result{}, err
		}
	}

	desiredObjects, buildErr := BuildCollector(params)
	if buildErr == nil {
		// Reconciliation has no requesting user, so automatic RBAC is limited to what an
		// authorized admission approved or what it granted before.
		desiredObjects, buildErr = collector.AuthorizeRBACManifests(ctx, params, r.authzKeySource, desiredObjects)
	}
	if buildErr != nil {
		return collectorStatus.HandleReconcileStatus(ctx, log, params, instance, buildErr)
	}

	ownedObjects, err := r.findOtelOwnedObjects(ctx, params)
	if err != nil {
		return ctrl.Result{}, err
	}

	err = reconcileDesiredObjects(ctx, r.Client, log, &instance, params.Scheme, desiredObjects, ownedObjects)
	return collectorStatus.HandleReconcileStatus(ctx, log, params, instance, err)
}

// SetupWithManager tells the manager what our controller is interested in.
func (r *OpenTelemetryCollectorReconciler) SetupWithManager(mgr ctrl.Manager) error {
	err := r.SetupCaches(mgr)
	if err != nil {
		return err
	}

	ctrlBuilder := ctrl.NewControllerManagedBy(mgr).
		For(&v1beta1.OpenTelemetryCollector{})
	ownAll(ctrlBuilder, r.GetOwnedResourceTypes())

	return ctrlBuilder.Complete(r)
}

// SetupCaches sets up caching and indexing for our controller.
func (r *OpenTelemetryCollectorReconciler) SetupCaches(cluster cluster.Cluster) error {
	return indexOwnedResources(context.Background(), cluster, collectorOwnerKind, r.GetOwnedResourceTypes())
}

// GetOwnedResourceTypes returns all the resource types the controller can own. Even though this method returns an array
// of client.Object, these are (empty) example structs rather than actual resources.
func (r *OpenTelemetryCollectorReconciler) GetOwnedResourceTypes() []client.Object {
	ownedResources := []client.Object{
		&corev1.ConfigMap{},
		&corev1.ServiceAccount{},
		&corev1.Service{},
		&appsv1.Deployment{},
		&appsv1.DaemonSet{},
		&appsv1.StatefulSet{},
		&networkingv1.Ingress{},
		&networkingv1.NetworkPolicy{},
		&autoscalingv2.HorizontalPodAutoscaler{},
		&policyV1.PodDisruptionBudget{},
		&v1alpha1.TargetAllocator{},
	}

	if r.config.Internal.CreateClusterRBACPermissions == rbac.Available {
		ownedResources = append(ownedResources, &rbacv1.ClusterRole{})
		ownedResources = append(ownedResources, &rbacv1.ClusterRoleBinding{})
	}

	if r.config.PrometheusCRAvailability == prometheus.Available {
		ownedResources = append(ownedResources, &monitoringv1.PodMonitor{})
		ownedResources = append(ownedResources, &monitoringv1.ServiceMonitor{})
	}

	if r.config.OpenShiftRoutesAvailability == openshift.RoutesAvailable {
		ownedResources = append(ownedResources, &routev1.Route{})
	}

	if r.config.GatewayAPIsAvailability == gatewayapi.ApiAvailable {
		ownedResources = append(ownedResources, &gatewayv1.HTTPRoute{})
	}

	return ownedResources
}

const collectorFinalizer = "opentelemetrycollector.opentelemetry.io/finalizer"

func rbacEnabled(cfg config.Config) bool {
	return cfg.Internal.CreateClusterRBACPermissions == rbac.Available || cfg.Internal.CreateNamespacedRBACPermissions == rbac.Available
}

func (r *OpenTelemetryCollectorReconciler) finalizeCollector(ctx context.Context, params manifests.Params) error {
	// RBAC objects without owner references need to be deleted explicitly.
	objectTypes, skippedKinds := unreferencedRBACTypes(params.Config)
	if len(skippedKinds) > 0 {
		r.log.Info("The operator cannot manage these RBAC kinds, so objects of these kinds created for the collector earlier, if any, are not deleted",
			"opentelemetrycollector", client.ObjectKeyFromObject(&params.OtelCol),
			"kinds", skippedKinds,
			"selector", unreferencedRBACSelector(params).String())
	}
	if len(objectTypes) == 0 {
		return nil
	}
	objects, err := r.findUnreferencedRBACObjects(ctx, params, objectTypes)
	if err != nil {
		return err
	}
	return deleteObjects(ctx, r.Client, r.log, objects)
}

func maybeAddFinalizer(params manifests.Params, instance *v1beta1.OpenTelemetryCollector) bool {
	if rbacEnabled(params.Config) && !controllerutil.ContainsFinalizer(instance, collectorFinalizer) {
		return controllerutil.AddFinalizer(instance, collectorFinalizer)
	}
	return false
}

func removeFinalizer(ctx context.Context, r *OpenTelemetryCollectorReconciler, params manifests.Params, instance *v1beta1.OpenTelemetryCollector) (*metav1.Time, error) {
	deletionTimestamp := instance.GetDeletionTimestamp()
	if deletionTimestamp != nil || !rbacEnabled(params.Config) {
		if controllerutil.ContainsFinalizer(instance, collectorFinalizer) {
			// If the finalization logic fails, don't remove the finalizer so
			// that we can retry during the next reconciliation.
			if err := r.finalizeCollector(ctx, params); err != nil {
				return deletionTimestamp, err
			}

			// Once all finalizers have been
			// removed, the object will be deleted.
			if controllerutil.RemoveFinalizer(instance, collectorFinalizer) {
				err := r.Update(ctx, instance)
				if err != nil {
					return deletionTimestamp, err
				}
			}
		}
	}
	return deletionTimestamp, nil
}
