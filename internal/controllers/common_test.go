// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package controllers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/event"
)

func TestOwnerIndexKey(t *testing.T) {
	tests := []struct {
		ownerKind string
		want      string
	}{
		{"OpenTelemetryCollector", ".metadata.owner.opentelemetrycollector"},
		{"TargetAllocator", ".metadata.owner.targetallocator"},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, ownerIndexKey(tt.ownerKind), "ownerKind=%s", tt.ownerKind)
	}
}

func TestOwnerIndexKey_DifferentKindsProduceDifferentKeys(t *testing.T) {
	// Two owner kinds must map to different index keys so their field indexes can
	// coexist on the same resource type without conflicting.
	assert.NotEqual(t,
		ownerIndexKey("OpenTelemetryCollector"),
		ownerIndexKey("TargetAllocator"),
	)
}

// TestFindOwnedObjects verifies that findOwnedObjects correctly partitions owned objects by owner
// kind, so that querying for one kind does not return objects whose controller owner is a different
// kind, even when the owner name is the same.
func TestFindOwnedObjects(t *testing.T) {
	trueVal := true
	const ns = "default"

	cmA := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cm-a",
			Namespace: ns,
			UID:       "uid-a",
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "opentelemetry.io/v1alpha1",
				Kind:       "KindA",
				Name:       "owner",
				UID:        "uid-owner-a",
				Controller: &trueVal,
			}},
		},
	}
	cmB := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cm-b",
			Namespace: ns,
			UID:       "uid-b",
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "opentelemetry.io/v1alpha1",
				Kind:       "KindB",
				Name:       "owner",
				UID:        "uid-owner-b",
				Controller: &trueVal,
			}},
		},
	}
	cmNoOwner := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "cm-no-owner", Namespace: ns, UID: "uid-no-owner"},
	}

	ownedTypes := []client.Object{&corev1.ConfigMap{}}
	cl := fake.NewClientBuilder().
		WithScheme(testScheme).
		WithObjects(cmA, cmB, cmNoOwner).
		WithIndex(&corev1.ConfigMap{}, ownerIndexKey("KindA"), controllerOwnerIndexFunc("KindA")).
		WithIndex(&corev1.ConfigMap{}, ownerIndexKey("KindB"), controllerOwnerIndexFunc("KindB")).
		Build()

	t.Run("finds only objects owned by KindA", func(t *testing.T) {
		found, err := findOwnedObjects(t.Context(), cl, "KindA", ownedTypes, ns, "owner")
		require.NoError(t, err)
		require.Len(t, found, 1)
		for _, obj := range found {
			assert.Equal(t, cmA.Name, obj.GetName())
		}
	})

	t.Run("finds only objects owned by KindB", func(t *testing.T) {
		found, err := findOwnedObjects(t.Context(), cl, "KindB", ownedTypes, ns, "owner")
		require.NoError(t, err)
		require.Len(t, found, 1)
		for _, obj := range found {
			assert.Equal(t, cmB.Name, obj.GetName())
		}
	})

	t.Run("finds nothing for an unknown owner name", func(t *testing.T) {
		found, err := findOwnedObjects(t.Context(), cl, "KindA", ownedTypes, ns, "other-owner")
		require.NoError(t, err)
		assert.Empty(t, found)
	})

	t.Run("objects without an owner reference are not returned", func(t *testing.T) {
		found, err := findOwnedObjects(t.Context(), cl, "KindA", ownedTypes, ns, "owner")
		require.NoError(t, err)
		for _, obj := range found {
			assert.NotEqual(t, cmNoOwner.Name, obj.GetName())
		}
	})

	t.Run("returns error when the index for the owner kind is not registered", func(t *testing.T) {
		unindexedClient := fake.NewClientBuilder().WithScheme(testScheme).WithObjects(cmA).Build()
		_, err := findOwnedObjects(t.Context(), unindexedClient, "KindA", ownedTypes, ns, "owner")
		assert.Error(t, err)
	})
}

func TestIgnoreHPAStatusUpdates(t *testing.T) {
	existing := &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{
			Name:            "test-collector",
			Namespace:       "default",
			ResourceVersion: "1",
			Labels:          map[string]string{"app.kubernetes.io/name": "test-collector"},
		},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			MinReplicas: ptr.To[int32](1),
			MaxReplicas: 3,
		},
	}

	tests := []struct {
		name   string
		update func(hpa *autoscalingv2.HorizontalPodAutoscaler)
		want   bool
	}{
		{
			name: "status only",
			update: func(hpa *autoscalingv2.HorizontalPodAutoscaler) {
				hpa.Status.CurrentReplicas = 2
				hpa.ManagedFields = []metav1.ManagedFieldsEntry{{Manager: "kube-controller-manager", Subresource: "status"}}
			},
			want: false,
		},
		{
			name: "current metrics only",
			update: func(hpa *autoscalingv2.HorizontalPodAutoscaler) {
				hpa.Status.CurrentMetrics = []autoscalingv2.MetricStatus{{
					Type: autoscalingv2.ResourceMetricSourceType,
					Resource: &autoscalingv2.ResourceMetricStatus{
						Name:    corev1.ResourceCPU,
						Current: autoscalingv2.MetricValueStatus{AverageUtilization: ptr.To[int32](42)},
					},
				}}
			},
			want: false,
		},
		{
			name: "conditions only",
			update: func(hpa *autoscalingv2.HorizontalPodAutoscaler) {
				hpa.Status.Conditions = []autoscalingv2.HorizontalPodAutoscalerCondition{{
					Type:   autoscalingv2.ScalingActive,
					Status: corev1.ConditionTrue,
				}}
			},
			want: false,
		},
		{
			name: "spec",
			update: func(hpa *autoscalingv2.HorizontalPodAutoscaler) {
				hpa.Spec.MaxReplicas = 5
			},
			want: true,
		},
		{
			name: "spec and status",
			update: func(hpa *autoscalingv2.HorizontalPodAutoscaler) {
				hpa.Spec.MaxReplicas = 5
				hpa.Status.CurrentReplicas = 2
			},
			want: true,
		},
		{
			name: "annotations",
			update: func(hpa *autoscalingv2.HorizontalPodAutoscaler) {
				hpa.Annotations = map[string]string{"example.com/key": "value"}
			},
			want: true,
		},
		{
			name: "deletion timestamp",
			update: func(hpa *autoscalingv2.HorizontalPodAutoscaler) {
				now := metav1.Now()
				hpa.DeletionTimestamp = &now
			},
			want: true,
		},
		{
			name: "labels",
			update: func(hpa *autoscalingv2.HorizontalPodAutoscaler) {
				hpa.Labels["app.kubernetes.io/name"] = "other"
			},
			want: true,
		},
		{
			name: "owner references",
			update: func(hpa *autoscalingv2.HorizontalPodAutoscaler) {
				hpa.OwnerReferences = []metav1.OwnerReference{{Kind: "OpenTelemetryCollector", Name: "test"}}
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updated := existing.DeepCopy()
			updated.ResourceVersion = "2"
			tt.update(updated)
			oldBefore, newBefore := existing.DeepCopy(), updated.DeepCopy()
			assert.Equal(t, tt.want, ignoreHPAStatusUpdates.Update(event.UpdateEvent{ObjectOld: existing, ObjectNew: updated}))
			assert.Equal(t, oldBefore, existing, "the predicate must not change the old object")
			assert.Equal(t, newBefore, updated, "the predicate must not change the new object")
		})
	}

	assert.True(t, ignoreHPAStatusUpdates.Create(event.CreateEvent{Object: existing}))
	assert.True(t, ignoreHPAStatusUpdates.Delete(event.DeleteEvent{Object: existing}))
}
