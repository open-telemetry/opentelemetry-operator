// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package controllers

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/go-logr/logr"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	rbacv1 "k8s.io/api/rbac/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"
	"sigs.k8s.io/controller-runtime/pkg/cluster"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	"github.com/open-telemetry/opentelemetry-operator/internal/manifests"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/collector"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/opampbridge"
	"github.com/open-telemetry/opentelemetry-operator/internal/manifests/targetallocator"
)

func isNamespaceScoped(obj client.Object) bool {
	switch obj.(type) {
	case *rbacv1.ClusterRole, *rbacv1.ClusterRoleBinding:
		return false
	default:
		// Check for OpenShift SecurityContextConstraints (unstructured)
		if obj.GetObjectKind().GroupVersionKind().Kind == "SecurityContextConstraints" {
			return false
		}
		return true
	}
}

// BuildCollector returns the generation and collected errors of all manifests for a given instance.
func BuildCollector(params manifests.Params) ([]client.Object, error) {
	builders := []manifests.Builder[manifests.Params]{
		collector.Build,
	}
	var resources []client.Object
	for _, builder := range builders {
		objs, err := builder(params)
		if err != nil {
			return nil, err
		}
		resources = append(resources, objs...)
	}
	return resources, nil
}

// BuildOpAMPBridge returns the generation and collected errors of all manifests for a given instance.
func BuildOpAMPBridge(params manifests.Params) ([]client.Object, error) {
	builders := []manifests.Builder[manifests.Params]{
		opampbridge.Build,
	}
	var resources []client.Object
	for _, builder := range builders {
		objs, err := builder(params)
		if err != nil {
			return nil, err
		}
		resources = append(resources, objs...)
	}
	return resources, nil
}

// BuildTargetAllocator returns the generation and collected errors of all manifests for a given instance.
func BuildTargetAllocator(params targetallocator.Params) ([]client.Object, error) {
	builders := []manifests.Builder[targetallocator.Params]{
		targetallocator.Build,
	}
	var resources []client.Object
	for _, builder := range builders {
		objs, err := builder(params)
		if err != nil {
			return nil, err
		}
		resources = append(resources, objs...)
	}
	return resources, nil
}

// getList queries the Kubernetes API to list the requested resource, setting the list l of type T.
func getList[T client.Object](ctx context.Context, cl client.Client, l T, options ...client.ListOption) (map[types.UID]client.Object, error) {
	ownedObjects := map[types.UID]client.Object{}
	gvk, err := apiutil.GVKForObject(l, cl.Scheme())
	if err != nil {
		return nil, err
	}
	gvk.Kind = fmt.Sprintf("%sList", gvk.Kind)
	list, err := cl.Scheme().New(gvk)
	if err != nil {
		return nil, fmt.Errorf("unable to list objects of type %s: %w", gvk.Kind, err)
	}

	objList := list.(client.ObjectList)

	err = cl.List(ctx, objList, options...)
	if err != nil {
		return ownedObjects, fmt.Errorf("error listing %T: %w", l, err)
	}
	objs, err := apimeta.ExtractList(objList)
	if err != nil {
		return ownedObjects, fmt.Errorf("error listing %T: %w", l, err)
	}
	for i := range objs {
		typedObj, ok := objs[i].(T)
		if !ok {
			return ownedObjects, fmt.Errorf("error listing %T: %w", l, err)
		}
		ownedObjects[typedObj.GetUID()] = typedObj
	}
	return ownedObjects, nil
}

// ownerIndexKey returns the cache index key used to look up the objects owned by an owner of the given kind. The key
// contains the owner kind because an index name can only be registered once per resource type, and controllers for
// different owner kinds own overlapping resource types.
func ownerIndexKey(ownerKind string) string {
	return fmt.Sprintf(".metadata.owner.%s", strings.ToLower(ownerKind))
}

// indexOwnedResources indexes the given resource types by the name of their controller owner of kind ownerKind,
// making them listable with findOwnedObjects.
func indexOwnedResources(ctx context.Context, cluster cluster.Cluster, ownerKind string, ownedTypes []client.Object) error {
	indexKey := ownerIndexKey(ownerKind)
	for _, resource := range ownedTypes {
		if err := cluster.GetCache().IndexField(ctx, resource, indexKey, controllerOwnerIndexFunc(ownerKind)); err != nil {
			return err
		}
	}
	return nil
}

// controllerOwnerIndexFunc returns the index function used by indexOwnedResources to index objects by the name
// of their controller owner of kind ownerKind.
func controllerOwnerIndexFunc(ownerKind string) func(client.Object) []string {
	return func(rawObj client.Object) []string {
		owner := metav1.GetControllerOf(rawObj)
		if owner == nil || owner.Kind != ownerKind {
			return nil
		}
		return []string{owner.Name}
	}
}

// findOwnedObjects lists the objects of the given types owned by the owner of kind ownerKind identified by namespace
// and name. It requires indexOwnedResources to have been called for the same owner kind and resource types.
func findOwnedObjects(ctx context.Context, cl client.Client, ownerKind string, ownedTypes []client.Object, namespace, name string) (map[types.UID]client.Object, error) {
	ownedObjects := map[types.UID]client.Object{}
	listOpts := []client.ListOption{
		client.InNamespace(namespace),
		client.MatchingFields{ownerIndexKey(ownerKind): name},
	}
	for _, objectType := range ownedTypes {
		objs, err := getList(ctx, cl, objectType, listOpts...)
		if err != nil {
			return nil, err
		}
		maps.Copy(ownedObjects, objs)
	}
	return ownedObjects, nil
}

// ownAll makes the controller being built watch all the given resource types as owned resources.
func ownAll(ctrlBuilder *builder.Builder, ownedTypes []client.Object) {
	for _, resource := range ownedTypes {
		if _, ok := resource.(*autoscalingv2.HorizontalPodAutoscaler); ok {
			ctrlBuilder.Owns(resource, builder.WithPredicates(ignoreHPAStatusUpdates))
			continue
		}
		ctrlBuilder.Owns(resource)
	}
}

// ignoreHPAStatusUpdates drops update events that change only the status of a HorizontalPodAutoscaler.
// The HorizontalPodAutoscaler controller writes the status on every sync, and reconciliation does not read it.
var ignoreHPAStatusUpdates = predicate.Funcs{
	UpdateFunc: func(e event.UpdateEvent) bool {
		return !isHPAStatusUpdate(e.ObjectOld, e.ObjectNew)
	},
}

// isHPAStatusUpdate reports whether oldObj and newObj are HorizontalPodAutoscalers that differ only in
// their status, resource version, or managed fields. A HorizontalPodAutoscaler does not increment
// metadata.generation when its spec changes, so the generation cannot be used for this check.
func isHPAStatusUpdate(oldObj, newObj client.Object) bool {
	oldHPA, okOld := oldObj.(*autoscalingv2.HorizontalPodAutoscaler)
	newHPA, okNew := newObj.(*autoscalingv2.HorizontalPodAutoscaler)
	if !okOld || !okNew {
		return false
	}
	oldHPA, newHPA = oldHPA.DeepCopy(), newHPA.DeepCopy()
	for _, hpa := range []*autoscalingv2.HorizontalPodAutoscaler{oldHPA, newHPA} {
		hpa.Status = autoscalingv2.HorizontalPodAutoscalerStatus{}
		hpa.ResourceVersion = ""
		hpa.ManagedFields = nil
	}
	return apiequality.Semantic.DeepEqual(oldHPA, newHPA)
}

// reconcileDesiredObjects runs the reconcile process using the mutateFn over the given list of objects.
func reconcileDesiredObjects(ctx context.Context, kubeClient client.Client, logger logr.Logger, owner metav1.Object, scheme *runtime.Scheme, desiredObjects []client.Object, ownedObjects map[types.UID]client.Object) error {
	var errs []error
	for _, desired := range desiredObjects {
		l := logger.WithValues(
			"object_name", desired.GetName(),
			"object_kind", desired.GetObjectKind(),
		)
		if isNamespaceScoped(desired) && desired.GetNamespace() == owner.GetNamespace() {
			if setErr := ctrl.SetControllerReference(owner, desired, scheme); setErr != nil {
				l.Error(setErr, "failed to set controller owner reference to desired")
				errs = append(errs, setErr)
				continue
			}
		}
		// existing is an object the controller runtime will hydrate for us
		// we obtain the existing object by deep copying the desired object because it's the most convenient way
		existing := desired.DeepCopyObject().(client.Object)
		mutateFn := manifests.MutateFuncFor(existing, desired)
		var op controllerutil.OperationResult
		crudErr := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			result, createOrUpdateErr := ctrl.CreateOrUpdate(ctx, kubeClient, existing, mutateFn)
			op = result
			return createOrUpdateErr
		})
		if crudErr != nil && errors.As(crudErr, &manifests.ImmutableChangeErr) {
			l.Error(crudErr, "detected immutable field change, trying to delete, new object will be created on next reconcile", "existing", existing.GetName())
			delErr := kubeClient.Delete(ctx, existing)
			if delErr != nil {
				return delErr
			}
			continue
		} else if crudErr != nil {
			l.Error(crudErr, "failed to configure desired")
			errs = append(errs, crudErr)
			continue
		}

		l.V(1).Info(fmt.Sprintf("desired has been %s", op))
		// This object is still managed by the operator, remove it from the list of objects to prune
		delete(ownedObjects, existing.GetUID())
	}
	if len(errs) > 0 {
		return fmt.Errorf("failed to create objects for %s: %w", owner.GetName(), errors.Join(errs...))
	}
	// Pruning owned objects in the cluster which are not should not be present after the reconciliation.
	err := deleteObjects(ctx, kubeClient, logger, ownedObjects)
	if err != nil {
		return fmt.Errorf("failed to prune objects for %s: %w", owner.GetName(), err)
	}
	return nil
}

func deleteObjects(ctx context.Context, kubeClient client.Client, logger logr.Logger, objects map[types.UID]client.Object) error {
	// Pruning owned objects in the cluster which are not should not be present after the reconciliation.
	pruneErrs := []error{}
	for _, obj := range objects {
		l := logger.WithValues(
			"object_name", obj.GetName(),
			"object_kind", obj.GetObjectKind().GroupVersionKind(),
		)

		l.Info("pruning unmanaged resource")
		err := kubeClient.Delete(ctx, obj)
		if err != nil {
			l.Error(err, "failed to delete resource")
			pruneErrs = append(pruneErrs, err)
		}
	}
	return errors.Join(pruneErrs...)
}
