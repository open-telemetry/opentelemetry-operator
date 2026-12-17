// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package upgrade

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/tools/events"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/pkg/constants"
)

func TestUpgradeRetriesFailedUpdate(t *testing.T) {
	for _, tc := range []struct {
		name          string
		failures      int
		wantUpdates   int
		wantImageJava string
	}{
		{name: "succeeds after transient failures", failures: 2, wantUpdates: 3, wantImageJava: "new/java:2"},
		{name: "gives up after the last attempt", failures: 100, wantUpdates: 3, wantImageJava: "old/java:1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			orig := upgradeBackoff
			upgradeBackoff = wait.Backoff{Duration: time.Millisecond, Factor: 1, Steps: 3}
			t.Cleanup(func() { upgradeBackoff = orig })

			inst := &v1alpha1.Instrumentation{
				ObjectMeta: metav1.ObjectMeta{
					Name:        "my-inst",
					Namespace:   "default",
					Annotations: map[string]string{constants.AnnotationDefaultAutoInstrumentationJava: "old/java:1"},
				},
				Spec: v1alpha1.InstrumentationSpec{Java: v1alpha1.Java{Image: "old/java:1"}},
			}
			updates := 0
			c := fake.NewClientBuilder().
				WithScheme(testScheme).
				WithObjects(inst).
				WithStatusSubresource(&v1alpha1.Instrumentation{}).
				WithInterceptorFuncs(interceptor.Funcs{
					Update: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
						updates++
						if updates <= tc.failures {
							return errors.New("failed calling webhook: x509: certificate signed by unknown authority")
						}
						return cl.Update(ctx, obj, opts...)
					},
				}).
				Build()

			cfg := config.Config{AutoInstrumentationJavaImage: "new/java:2", EnableJavaAutoInstrumentation: true}
			up := NewInstrumentationUpgrade(c, zap.New(), &events.FakeRecorder{}, cfg)
			require.NoError(t, up.ManagedInstances(t.Context()))

			got := &v1alpha1.Instrumentation{}
			require.NoError(t, c.Get(t.Context(), client.ObjectKeyFromObject(inst), got))
			assert.Equal(t, tc.wantUpdates, updates)
			assert.Equal(t, tc.wantImageJava, got.Spec.Java.Image)
			assert.Equal(t, tc.wantImageJava, got.Annotations[constants.AnnotationDefaultAutoInstrumentationJava])
		})
	}
}
