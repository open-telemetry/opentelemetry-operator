// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sidecar

import (
	"context"
	"errors"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	colfeaturegate "go.opentelemetry.io/collector/featuregate"
	v1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	kubeTesting "k8s.io/client-go/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	fakeClient "sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
	"github.com/open-telemetry/opentelemetry-operator/pkg/featuregate"
)

func newFakeReviewer(allowed bool, err error) *rbac.Reviewer {
	c := fake.NewClientset()
	c.PrependReactor("create", "subjectaccessreviews", func(action kubeTesting.Action) (bool, runtime.Object, error) {
		sar := action.(kubeTesting.CreateAction).GetObject().DeepCopyObject().(*v1.SubjectAccessReview)
		if err != nil {
			return true, sar, err
		}
		sar.Status.Allowed = allowed
		if !allowed {
			sar.Status.Denied = true
		}
		return true, sar, nil
	})
	return rbac.NewReviewer(c)
}

func newFakeClient(t *testing.T, objs ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, v1beta1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))
	return fakeClient.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
}

func sidecarCollector(name, namespace string) *v1beta1.OpenTelemetryCollector {
	return &v1beta1.OpenTelemetryCollector{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Mode: v1beta1.ModeSidecar,
		},
	}
}

func TestGetCollectorInstanceCrossNamespace(t *testing.T) {
	podNS := corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ns"}}
	targetNS := "otel-ns"
	collectorName := "my-collector"
	col := sidecarCollector(collectorName, targetNS)
	sameNSCol := sidecarCollector(collectorName, "app-ns")

	tests := []struct {
		name            string
		annotation      string
		podSA           string
		sarAllowed      bool
		sarErr          error
		gateEnabled     bool
		expectErr       error
		expectCollector bool
	}{
		{
			name:            "same-namespace, gate on — no SAR, injection proceeds",
			annotation:      collectorName,
			podSA:           "my-sa",
			gateEnabled:     true,
			expectCollector: true,
		},
		{
			name:            "cross-namespace, SAR allowed — injection proceeds",
			annotation:      targetNS + "/" + collectorName,
			podSA:           "my-sa",
			sarAllowed:      true,
			gateEnabled:     true,
			expectCollector: true,
		},
		{
			name:        "cross-namespace, SAR denied — injection skipped",
			annotation:  targetNS + "/" + collectorName,
			podSA:       "my-sa",
			sarAllowed:  false,
			gateEnabled: true,
			expectErr:   errCrossNamespaceNotAuthorized,
		},
		{
			name:        "cross-namespace, SAR error — injection skipped",
			annotation:  targetNS + "/" + collectorName,
			podSA:       "my-sa",
			sarErr:      errors.New("api unavailable"),
			gateEnabled: true,
			expectErr:   errCrossNamespaceNotAuthorized,
		},
		{
			name:            "cross-namespace, gate off — no SAR, injection proceeds",
			annotation:      targetNS + "/" + collectorName,
			podSA:           "my-sa",
			gateEnabled:     false,
			expectCollector: true,
		},
		{
			name:        "cross-namespace, empty SA — uses default",
			annotation:  targetNS + "/" + collectorName,
			podSA:       "",
			sarAllowed:  false,
			gateEnabled: true,
			expectErr:   errCrossNamespaceNotAuthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := colfeaturegate.GlobalRegistry()
			current := featuregate.EnableCrossNamespaceInjectionAuthorization.IsEnabled()
			require.NoError(t, registry.Set(featuregate.EnableCrossNamespaceInjectionAuthorization.ID(), tt.gateEnabled))
			t.Cleanup(func() {
				require.NoError(t, registry.Set(featuregate.EnableCrossNamespaceInjectionAuthorization.ID(), current))
			})

			reviewer := newFakeReviewer(tt.sarAllowed, tt.sarErr)
			cl := newFakeClient(t, col.DeepCopy(), sameNSCol.DeepCopy(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ns"}})
			mutator := NewMutator(logr.Discard(), config.New(), cl, reviewer)

			result, err := mutator.getCollectorInstance(context.Background(), podNS, tt.annotation, tt.podSA)
			if tt.expectErr != nil {
				require.ErrorIs(t, err, tt.expectErr)
			} else {
				require.NoError(t, err)
			}
			if tt.expectCollector {
				assert.Equal(t, collectorName, result.Name)
				assert.Equal(t, v1beta1.ModeSidecar, result.Spec.Mode)
			}
		})
	}
}
