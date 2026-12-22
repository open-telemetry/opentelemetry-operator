// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package operator

import (
	"context"
	"fmt"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
)

const healthCacheSyncTimeout = 30 * time.Second

// HealthCache manages the informers that back Operator-mode health reports.
type HealthCache struct {
	cache cache.Cache
	log   logr.Logger
}

// NewHealthCache creates a cache for the resources used in Operator-mode health reports.
func NewHealthCache(log logr.Logger, restConfig *rest.Config, kubeClient client.Client) (*HealthCache, error) {
	healthCache, err := cache.New(restConfig, cache.Options{
		Scheme:                      kubeClient.Scheme(),
		Mapper:                      kubeClient.RESTMapper(),
		ReaderFailOnMissingInformer: true,
		DefaultTransform:            transformHealthObject,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create OpAMP health cache: %w", err)
	}
	return &HealthCache{cache: healthCache, log: log}, nil
}

// Reader returns the cache-backed reader for Collector and pod health.
func (c *HealthCache) Reader() client.Reader {
	return c.cache
}

// Start runs the informers until ctx is canceled and waits for their initial sync.
func (c *HealthCache) Start(ctx context.Context) error {
	syncCtx, cancelSync := context.WithTimeout(ctx, healthCacheSyncTimeout)
	defer cancelSync()

	for _, resource := range []client.Object{&v1beta1.OpenTelemetryCollector{}, &corev1.Pod{}} {
		if _, err := c.cache.GetInformer(syncCtx, resource); err != nil {
			return fmt.Errorf("failed to create health informer for %T: %w", resource, err)
		}
	}
	go func() {
		if err := c.cache.Start(ctx); err != nil {
			c.log.Error(err, "OpAMP health cache stopped with error")
			cancelSync()
		}
	}()

	if !c.cache.WaitForCacheSync(syncCtx) {
		return fmt.Errorf("failed to sync OpAMP health cache: %w", syncCtx.Err())
	}
	return nil
}

// Collector status selectors can match pods without any common label. Keep only
// the pod fields used for keying, selection, watch updates, and health reports.
func transformHealthObject(obj any) (any, error) {
	pod, ok := obj.(*corev1.Pod)
	if !ok {
		return cache.TransformStripManagedFields()(obj)
	}
	return &corev1.Pod{
		TypeMeta: pod.TypeMeta,
		ObjectMeta: metav1.ObjectMeta{
			Namespace:       pod.Namespace,
			Name:            pod.Name,
			UID:             pod.UID,
			ResourceVersion: pod.ResourceVersion,
			Labels:          pod.Labels,
		},
		Status: corev1.PodStatus{
			Phase:     pod.Status.Phase,
			StartTime: pod.Status.StartTime,
		},
	}, nil
}
