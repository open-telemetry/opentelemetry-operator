// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package openshift

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	typedcorev1 "k8s.io/client-go/kubernetes/typed/core/v1"
)

// recordingClientset records the context that the dashboard management uses to
// delete the ConfigMap, so the test can tell a live context from a canceled one.
type recordingClientset struct {
	kubernetes.Interface
	onDelete func(context.Context)
}

func (r recordingClientset) CoreV1() typedcorev1.CoreV1Interface {
	return recordingCoreV1{CoreV1Interface: r.Interface.CoreV1(), onDelete: r.onDelete}
}

type recordingCoreV1 struct {
	typedcorev1.CoreV1Interface
	onDelete func(context.Context)
}

func (r recordingCoreV1) ConfigMaps(namespace string) typedcorev1.ConfigMapInterface {
	return recordingConfigMaps{ConfigMapInterface: r.CoreV1Interface.ConfigMaps(namespace), onDelete: r.onDelete}
}

type recordingConfigMaps struct {
	typedcorev1.ConfigMapInterface
	onDelete func(context.Context)
}

func (r recordingConfigMaps) Delete(ctx context.Context, name string, opts metav1.DeleteOptions) error {
	r.onDelete(ctx)
	return r.ConfigMapInterface.Delete(ctx, name, opts)
}

func TestDashboardManagementDeletesConfigMapOnShutdown(t *testing.T) {
	var deleteContextErr error
	clientset := recordingClientset{
		Interface: fake.NewSimpleClientset(),
		onDelete: func(ctx context.Context) {
			deleteContextErr = ctx.Err()
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	errChan := make(chan error, 1)
	go func() {
		errChan <- NewDashboardManagement(clientset).Start(ctx)
	}()

	pollCtx, pollCancel := context.WithTimeout(ctx, 10*time.Second)
	defer pollCancel()

	err := wait.PollUntilContextCancel(pollCtx, 10*time.Millisecond, true, func(ctx context.Context) (bool, error) {
		_, getErr := clientset.CoreV1().ConfigMaps(openshiftDashboardsNamespace).Get(ctx, configMapName, metav1.GetOptions{})
		return getErr == nil, nil
	})
	require.NoError(t, err, "dashboard ConfigMap was not created")

	cancel()

	select {
	case startErr := <-errChan:
		require.NoError(t, startErr)
	case <-time.After(10 * time.Second):
		t.Fatal("dashboard management did not stop after cancellation")
	}

	assert.NoError(t, deleteContextErr, "ConfigMap was deleted with a canceled context")

	_, err = clientset.CoreV1().ConfigMaps(openshiftDashboardsNamespace).Get(context.Background(), configMapName, metav1.GetOptions{})
	assert.True(t, apierrors.IsNotFound(err), "dashboard ConfigMap was not deleted on shutdown")
}
