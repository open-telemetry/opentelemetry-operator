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

func sidecarCollector(name, namespace string, crossNS v1beta1.CrossNamespaceAccess) *v1beta1.OpenTelemetryCollector {
	return &v1beta1.OpenTelemetryCollector{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec: v1beta1.OpenTelemetryCollectorSpec{
			Mode:                 v1beta1.ModeSidecar,
			CrossNamespaceAccess: crossNS,
		},
	}
}

func TestGetCollectorInstanceCrossNamespace(t *testing.T) {
	podNS := corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ns"}}
	targetNS := "otel-ns"
	collectorName := "my-collector"

	tests := []struct {
		name            string
		annotation      string
		podSA           string
		sarAllowed      bool
		sarErr          error
		crAccess        v1beta1.CrossNamespaceAccess
		configAccess    string
		expectErr       error
		expectCollector bool
	}{
		{
			name:            "same-namespace, Authorized CR — no SAR, injection proceeds",
			annotation:      collectorName,
			podSA:           "my-sa",
			crAccess:        v1beta1.CrossNamespaceAccessAuthorized,
			expectCollector: true,
		},
		{
			name:            "cross-namespace, CR Authorized, SAR allowed — injection proceeds",
			annotation:      targetNS + "/" + collectorName,
			podSA:           "my-sa",
			sarAllowed:      true,
			crAccess:        v1beta1.CrossNamespaceAccessAuthorized,
			expectCollector: true,
		},
		{
			name:       "cross-namespace, CR Authorized, SAR denied — injection skipped",
			annotation: targetNS + "/" + collectorName,
			podSA:      "my-sa",
			sarAllowed: false,
			crAccess:   v1beta1.CrossNamespaceAccessAuthorized,
			expectErr:  errCrossNamespaceNotAuthorized,
		},
		{
			name:       "cross-namespace, CR Authorized, SAR error — injection skipped",
			annotation: targetNS + "/" + collectorName,
			podSA:      "my-sa",
			sarErr:     errors.New("api unavailable"),
			crAccess:   v1beta1.CrossNamespaceAccessAuthorized,
			expectErr:  errCrossNamespaceNotAuthorized,
		},
		{
			name:            "cross-namespace, CR Open — no SAR, injection proceeds",
			annotation:      targetNS + "/" + collectorName,
			podSA:           "my-sa",
			crAccess:        v1beta1.CrossNamespaceAccessOpen,
			expectCollector: true,
		},
		{
			name:            "cross-namespace, flag Open, CR unset — no SAR",
			annotation:      targetNS + "/" + collectorName,
			podSA:           "my-sa",
			configAccess:    string(v1beta1.CrossNamespaceAccessOpen),
			expectCollector: true,
		},
		{
			name:         "cross-namespace, flag Authorized, CR unset — SAR denied",
			annotation:   targetNS + "/" + collectorName,
			podSA:        "my-sa",
			sarAllowed:   false,
			configAccess: string(v1beta1.CrossNamespaceAccessAuthorized),
			expectErr:    errCrossNamespaceNotAuthorized,
		},
		{
			name:            "cross-namespace, flag Authorized, CR unset — SAR allowed",
			annotation:      targetNS + "/" + collectorName,
			podSA:           "my-sa",
			sarAllowed:      true,
			configAccess:    string(v1beta1.CrossNamespaceAccessAuthorized),
			expectCollector: true,
		},
		{
			name:            "cross-namespace, flag Authorized, CR Open — SAR still enforced",
			annotation:      targetNS + "/" + collectorName,
			podSA:           "my-sa",
			sarAllowed:      true,
			crAccess:        v1beta1.CrossNamespaceAccessOpen,
			configAccess:    string(v1beta1.CrossNamespaceAccessAuthorized),
			expectCollector: true,
		},
		{
			name:         "cross-namespace, flag Disabled — injection blocked",
			annotation:   targetNS + "/" + collectorName,
			podSA:        "my-sa",
			configAccess: "Disabled",
			expectErr:    errCrossNamespaceDisabled,
		},
		{
			name:         "cross-namespace, flag Disabled, CR Open — still blocked",
			annotation:   targetNS + "/" + collectorName,
			podSA:        "my-sa",
			crAccess:     v1beta1.CrossNamespaceAccessOpen,
			configAccess: "Disabled",
			expectErr:    errCrossNamespaceDisabled,
		},
		{
			name:       "cross-namespace, empty SA — uses default SA",
			annotation: targetNS + "/" + collectorName,
			podSA:      "",
			sarAllowed: false,
			crAccess:   v1beta1.CrossNamespaceAccessAuthorized,
			expectErr:  errCrossNamespaceNotAuthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			col := sidecarCollector(collectorName, targetNS, tt.crAccess)
			sameNSCol := sidecarCollector(collectorName, "app-ns", tt.crAccess)

			reviewer := newFakeReviewer(tt.sarAllowed, tt.sarErr)
			cl := newFakeClient(t, col.DeepCopy(), sameNSCol.DeepCopy(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ns"}})
			cfg := config.New()
			cfg.CrossNamespaceAccess = tt.configAccess
			mutator := NewMutator(logr.Discard(), cfg, cl, reviewer)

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
