// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package instrumentation

import (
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
	"k8s.io/client-go/tools/events"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
	"github.com/open-telemetry/opentelemetry-operator/pkg/featuregate"
)

func newFakeReviewer(allowed bool, sarErr error) *rbac.Reviewer {
	c := fake.NewClientset()
	c.PrependReactor("create", "subjectaccessreviews", func(action kubeTesting.Action) (bool, runtime.Object, error) {
		sar := action.(kubeTesting.CreateAction).GetObject().DeepCopyObject().(*v1.SubjectAccessReview)
		if sarErr != nil {
			return true, sar, sarErr
		}
		sar.Status.Allowed = allowed
		if !allowed {
			sar.Status.Denied = true
		}
		return true, sar, nil
	})
	return rbac.NewReviewer(c)
}

func TestGetInstrumentationInstanceCrossNamespace(t *testing.T) {
	podNS := corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ns"}}
	targetNS := "otel-ns"
	instName := "my-inst"

	sameNSInst := &v1alpha1.Instrumentation{
		ObjectMeta: metav1.ObjectMeta{Name: instName, Namespace: "app-ns"},
	}
	crossNSInst := &v1alpha1.Instrumentation{
		ObjectMeta: metav1.ObjectMeta{Name: instName, Namespace: targetNS},
	}

	require.NoError(t, k8sClient.Create(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ns"}}))
	defer func() {
		_ = k8sClient.Delete(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ns"}})
	}()
	require.NoError(t, k8sClient.Create(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: targetNS}}))
	defer func() {
		_ = k8sClient.Delete(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: targetNS}})
	}()
	require.NoError(t, k8sClient.Create(t.Context(), sameNSInst))
	defer func() { _ = k8sClient.Delete(t.Context(), sameNSInst) }()
	require.NoError(t, k8sClient.Create(t.Context(), crossNSInst))
	defer func() { _ = k8sClient.Delete(t.Context(), crossNSInst) }()

	tests := []struct {
		name        string
		annotation  string
		podSA       string
		sarAllowed  bool
		sarErr      error
		gateEnabled bool
		expectInst  bool
		expectErr   bool
	}{
		{
			name:        "same-namespace, gate on — no SAR, returns instrumentation",
			annotation:  instName,
			podSA:       "my-sa",
			gateEnabled: true,
			expectInst:  true,
		},
		{
			name:        "cross-namespace, SAR allowed — returns instrumentation",
			annotation:  targetNS + "/" + instName,
			podSA:       "my-sa",
			sarAllowed:  true,
			gateEnabled: true,
			expectInst:  true,
		},
		{
			name:        "cross-namespace, SAR denied — returns error",
			annotation:  targetNS + "/" + instName,
			podSA:       "my-sa",
			sarAllowed:  false,
			gateEnabled: true,
			expectErr:   true,
		},
		{
			name:        "cross-namespace, SAR error — returns error",
			annotation:  targetNS + "/" + instName,
			podSA:       "my-sa",
			sarErr:      errors.New("api unavailable"),
			gateEnabled: true,
			expectErr:   true,
		},
		{
			name:        "cross-namespace, empty SA — uses default",
			annotation:  targetNS + "/" + instName,
			podSA:       "",
			sarAllowed:  false,
			gateEnabled: true,
			expectErr:   true,
		},
		{
			name:        "cross-namespace, gate off — no SAR, returns instrumentation",
			annotation:  targetNS + "/" + instName,
			podSA:       "my-sa",
			gateEnabled: false,
			expectInst:  true,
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
			mutator := &instPodMutator{
				Client:   k8sClient,
				Logger:   logr.Discard(),
				Recorder: events.NewFakeRecorder(10),
				config:   config.New(),
				reviewer: reviewer,
			}

			pod := corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Namespace:   "app-ns",
					Annotations: map[string]string{annotationInjectJava: tt.annotation},
				},
				Spec: corev1.PodSpec{
					ServiceAccountName: tt.podSA,
					Containers:         []corev1.Container{{Name: "app"}},
				},
			}

			inst, err := mutator.getInstrumentationInstance(t.Context(), podNS, pod, annotationInjectJava)
			if tt.expectErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, errCrossNamespaceNotAuthorized)
				assert.Nil(t, inst)
			} else {
				require.NoError(t, err)
			}
			if tt.expectInst {
				require.NotNil(t, inst)
				assert.Equal(t, instName, inst.Name)
			}
		})
	}
}
