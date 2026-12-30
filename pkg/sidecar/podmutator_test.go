// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package sidecar

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/open-telemetry/opentelemetry-operator/internal/config"
)

func testScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, appsv1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))
	return scheme
}

func newTestClient(t *testing.T, objs ...client.Object) client.Client {
	t.Helper()
	return fake.NewClientBuilder().WithScheme(testScheme(t)).WithObjects(objs...).Build()
}

func testOwnerObjects() (*appsv1.Deployment, *appsv1.ReplicaSet) {
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-deployment",
			Namespace: "my-namespace",
			UID:       "deployment-uid",
		},
	}
	replicaSet := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-replicaset",
			Namespace: "my-namespace",
			UID:       "replicaset-uid",
			OwnerReferences: []metav1.OwnerReference{
				{Kind: "Deployment", Name: deployment.Name},
			},
		},
	}
	return deployment, replicaSet
}

func TestPodReferencesUsesCacheWhenAvailable(t *testing.T) {
	deployment, replicaSet := testOwnerObjects()
	ns := corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "my-namespace"}}

	apiReaderCalls := 0
	apiReader := fake.NewClientBuilder().
		WithScheme(testScheme(t)).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				apiReaderCalls++
				return c.Get(ctx, key, obj, opts...)
			},
		}).
		Build()

	mutator := &sidecarPodMutator{
		client:    newTestClient(t, deployment, replicaSet),
		apiReader: apiReader,
		logger:    logger,
		config:    config.New(),
	}

	references := mutator.podReferences(context.Background(), []metav1.OwnerReference{
		{Kind: "ReplicaSet", Name: replicaSet.Name},
	}, ns)

	require.NotNil(t, references.replicaset)
	require.NotNil(t, references.deployment)
	assert.Equal(t, replicaSet.Name, references.replicaset.Name)
	assert.Equal(t, deployment.Name, references.deployment.Name)
	assert.Zero(t, apiReaderCalls)
}

func TestPodReferencesFallsBackToUncachedReader(t *testing.T) {
	deployment, replicaSet := testOwnerObjects()
	ns := corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "my-namespace"}}

	apiReaderCalls := 0
	apiReader := fake.NewClientBuilder().
		WithScheme(testScheme(t)).
		WithObjects(deployment, replicaSet).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := ctx.Deadline(); !ok {
					return errors.New("uncached lookup has no deadline")
				}
				apiReaderCalls++
				return c.Get(ctx, key, obj, opts...)
			},
		}).
		Build()

	cacheClient := fake.NewClientBuilder().
		WithScheme(testScheme(t)).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(_ context.Context, _ client.WithWatch, _ client.ObjectKey, _ client.Object, _ ...client.GetOption) error {
				return errors.New("cache is not synced")
			},
		}).
		Build()

	mutator := &sidecarPodMutator{
		client:    cacheClient,
		apiReader: apiReader,
		logger:    logger,
		config:    config.New(),
	}

	references := mutator.podReferences(context.Background(), []metav1.OwnerReference{
		{Kind: "ReplicaSet", Name: replicaSet.Name},
	}, ns)

	require.NotNil(t, references.replicaset)
	require.NotNil(t, references.deployment)
	assert.Equal(t, replicaSet.Name, references.replicaset.Name)
	assert.Equal(t, replicaSet.UID, references.replicaset.UID)
	assert.Equal(t, deployment.Name, references.deployment.Name)
	assert.Equal(t, deployment.UID, references.deployment.UID)
	assert.Equal(t, 2, apiReaderCalls)
}
