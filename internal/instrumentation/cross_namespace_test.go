// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package instrumentation

import (
	"errors"
	"fmt"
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
	"k8s.io/client-go/tools/events"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/internal/rbac"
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

	require.NoError(t, k8sClient.Create(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ns"}}))
	defer func() {
		_ = k8sClient.Delete(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "app-ns"}})
	}()
	require.NoError(t, k8sClient.Create(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: targetNS}}))
	defer func() {
		_ = k8sClient.Delete(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: targetNS}})
	}()

	tests := []struct {
		name         string
		crossNS      bool
		podSA        string
		sarAllowed   bool
		sarErr       error
		crAccess     v1alpha1.CrossNamespaceAccess
		configAccess string
		expectInst   bool
		expectErr    error
	}{
		{
			name:       "same-namespace, CR Authorized — no SAR, returns instrumentation",
			crossNS:    false,
			podSA:      "my-sa",
			crAccess:   v1alpha1.CrossNamespaceAccessAuthorized,
			expectInst: true,
		},
		{
			name:       "cross-namespace, CR Authorized, SAR allowed — returns instrumentation",
			crossNS:    true,
			podSA:      "my-sa",
			sarAllowed: true,
			crAccess:   v1alpha1.CrossNamespaceAccessAuthorized,
			expectInst: true,
		},
		{
			name:       "cross-namespace, CR Authorized, SAR denied — returns error",
			crossNS:    true,
			podSA:      "my-sa",
			sarAllowed: false,
			crAccess:   v1alpha1.CrossNamespaceAccessAuthorized,
			expectErr:  errCrossNamespaceNotAuthorized,
		},
		{
			name:      "cross-namespace, CR Authorized, SAR error — returns error",
			crossNS:   true,
			podSA:     "my-sa",
			sarErr:    errors.New("api unavailable"),
			crAccess:  v1alpha1.CrossNamespaceAccessAuthorized,
			expectErr: errCrossNamespaceNotAuthorized,
		},
		{
			name:       "cross-namespace, CR Open — no SAR, returns instrumentation",
			crossNS:    true,
			podSA:      "my-sa",
			crAccess:   v1alpha1.CrossNamespaceAccessOpen,
			expectInst: true,
		},
		{
			name:         "cross-namespace, flag Open, CR unset — no SAR",
			crossNS:      true,
			podSA:        "my-sa",
			configAccess: string(v1alpha1.CrossNamespaceAccessOpen),
			expectInst:   true,
		},
		{
			name:         "cross-namespace, flag Authorized, CR unset — SAR denied",
			crossNS:      true,
			podSA:        "my-sa",
			sarAllowed:   false,
			configAccess: string(v1alpha1.CrossNamespaceAccessAuthorized),
			expectErr:    errCrossNamespaceNotAuthorized,
		},
		{
			name:         "cross-namespace, flag Authorized, CR unset — SAR allowed",
			crossNS:      true,
			podSA:        "my-sa",
			sarAllowed:   true,
			configAccess: string(v1alpha1.CrossNamespaceAccessAuthorized),
			expectInst:   true,
		},
		{
			name:         "cross-namespace, flag Authorized, CR Open — SAR still enforced",
			crossNS:      true,
			podSA:        "my-sa",
			sarAllowed:   true,
			crAccess:     v1alpha1.CrossNamespaceAccessOpen,
			configAccess: string(v1alpha1.CrossNamespaceAccessAuthorized),
			expectInst:   true,
		},
		{
			name:         "cross-namespace, flag Disabled — injection blocked",
			crossNS:      true,
			podSA:        "my-sa",
			configAccess: "Disabled",
			expectErr:    errCrossNamespaceDisabled,
		},
		{
			name:         "cross-namespace, flag Disabled, CR Open — still blocked",
			crossNS:      true,
			podSA:        "my-sa",
			crAccess:     v1alpha1.CrossNamespaceAccessOpen,
			configAccess: "Disabled",
			expectErr:    errCrossNamespaceDisabled,
		},
		{
			name:       "cross-namespace, empty SA — uses default SA",
			crossNS:    true,
			podSA:      "",
			sarAllowed: false,
			crAccess:   v1alpha1.CrossNamespaceAccessAuthorized,
			expectErr:  errCrossNamespaceNotAuthorized,
		},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			instName := fmt.Sprintf("inst-%d", i)
			sameNSInst := &v1alpha1.Instrumentation{
				ObjectMeta: metav1.ObjectMeta{Name: instName, Namespace: "app-ns"},
				Spec:       v1alpha1.InstrumentationSpec{CrossNamespaceAccess: tt.crAccess},
			}
			crossNSInst := &v1alpha1.Instrumentation{
				ObjectMeta: metav1.ObjectMeta{Name: instName, Namespace: targetNS},
				Spec:       v1alpha1.InstrumentationSpec{CrossNamespaceAccess: tt.crAccess},
			}
			require.NoError(t, k8sClient.Create(t.Context(), sameNSInst))
			t.Cleanup(func() { _ = k8sClient.Delete(t.Context(), sameNSInst) })
			require.NoError(t, k8sClient.Create(t.Context(), crossNSInst))
			t.Cleanup(func() { _ = k8sClient.Delete(t.Context(), crossNSInst) })

			annotation := instName
			if tt.crossNS {
				annotation = targetNS + "/" + instName
			}

			reviewer := newFakeReviewer(tt.sarAllowed, tt.sarErr)
			cfg := config.New()
			cfg.CrossNamespaceAccess = tt.configAccess
			mutator := &instPodMutator{
				Client:   k8sClient,
				Logger:   logr.Discard(),
				Recorder: events.NewFakeRecorder(10),
				config:   cfg,
				reviewer: reviewer,
			}

			pod := corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Namespace:   "app-ns",
					Annotations: map[string]string{annotationInjectJava: annotation},
				},
				Spec: corev1.PodSpec{
					ServiceAccountName: tt.podSA,
					Containers:         []corev1.Container{{Name: "app"}},
				},
			}

			inst, err := mutator.getInstrumentationInstance(t.Context(), podNS, pod, annotationInjectJava)
			if tt.expectErr != nil {
				require.ErrorIs(t, err, tt.expectErr)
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
