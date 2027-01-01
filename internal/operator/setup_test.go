// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package operator

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	"github.com/open-telemetry/opentelemetry-operator/internal/testenv"
)

func TestClientOptionsReadSecretsWithoutListPermission(t *testing.T) {
	env, err := testenv.Start(&envtest.Environment{}, scheme.Scheme)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, env.Stop()) })

	user, err := env.Env.AddUser(envtest.User{Name: "no-secret-access"}, nil)
	require.NoError(t, err)

	mgr, err := ctrl.NewManager(user.Config(), ctrl.Options{
		Scheme:  scheme.Scheme,
		Metrics: metricsserver.Options{BindAddress: "0"},
		Client:  clientOptions(),
	})
	require.NoError(t, err)

	mgrCtx, stopManager := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- mgr.Start(mgrCtx) }()
	t.Cleanup(func() {
		stopManager()
		assert.NoError(t, <-stopped)
	})
	<-mgr.Elected()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	err = mgr.GetClient().Get(ctx, client.ObjectKey{Namespace: "default", Name: "otlp-tls"}, &corev1.Secret{})
	assert.True(t, apierrors.IsForbidden(err), "expected a forbidden error, got: %v", err)
}
