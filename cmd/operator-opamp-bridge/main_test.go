// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"
	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/config"
)

func TestNewOperatorHealthCacheWatchPermissions(t *testing.T) {
	tests := []struct {
		name           string
		deniedResource string
	}{
		{name: "both granted"},
		{name: "cannot watch pods", deniedResource: "pods"},
		{name: "cannot watch collectors", deniedResource: "opentelemetrycollectors"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := logr.Discard()
			cfg := config.NewConfig(logger)
			cfg.ClusterConfig = &rest.Config{Host: "http://bridge.invalid"}
			directClient, err := cfg.GetKubernetesClient()
			require.NoError(t, err)
			kubeClient := &watchPermissionClient{Client: directClient, deniedResource: tt.deniedResource}

			cached, err := newOperatorHealthCache(t.Context(), logger, cfg, kubeClient)
			require.NoError(t, err)
			if tt.deniedResource == "" {
				require.NotNil(t, cached)
			} else {
				require.Nil(t, cached)
			}
			require.ElementsMatch(t, []authorizationv1.ResourceAttributes{
				{Verb: "watch", Group: "opentelemetry.io", Resource: "opentelemetrycollectors"},
				{Verb: "watch", Resource: "pods"},
			}, kubeClient.checked)
		})
	}
}

type watchPermissionClient struct {
	client.Client
	deniedResource string
	checked        []authorizationv1.ResourceAttributes
}

func (c *watchPermissionClient) Create(_ context.Context, obj client.Object, _ ...client.CreateOption) error {
	review := obj.(*authorizationv1.SelfSubjectAccessReview)
	c.checked = append(c.checked, *review.Spec.ResourceAttributes)
	review.Status.Allowed = c.deniedResource != review.Spec.ResourceAttributes.Resource
	return nil
}
