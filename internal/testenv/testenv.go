// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

// Package testenv provides utilities for envtest-based integration tests,
// reducing boilerplate in TestMain functions across the operator test suites.
package testenv

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlenvtest "sigs.k8s.io/controller-runtime/pkg/envtest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
)

// Environment holds the running envtest.Environment together with the REST
// configuration and a ready-to-use Kubernetes client.
type Environment struct {
	// Env is the underlying controller-runtime envtest.Environment.
	// Use it to access WebhookInstallOptions after starting.
	Env *ctrlenvtest.Environment
	// Config is the REST configuration for the running test cluster.
	Config *rest.Config
	// Client is a Kubernetes client connected to the test cluster.
	Client client.Client
}

// Start configures env with standard defaults, starts it, and returns an
// Environment with a Kubernetes client created using scheme.
//
// The following defaults are applied to env before starting:
//   - DownloadBinaryAssets is set to true.
//   - BinaryAssetsDirectory is populated from SetupEnvtestDefaultBinaryAssetsDirectory.
//   - The kube-apiserver advertise-address is set to 127.0.0.1 so that sandbox
//     environments without a default network route work correctly.
//
// Calls to Start from test processes that share BinaryAssetsDirectory run one
// at a time, see lockBinaryAssetsDirectory.
func Start(env *ctrlenvtest.Environment, scheme *runtime.Scheme) (*Environment, error) {
	binaryAssetsDir, err := ctrlenvtest.SetupEnvtestDefaultBinaryAssetsDirectory()
	if err != nil {
		fmt.Printf("failed to find setup-envtest assets directory, using a temporary one: %v\n", err)
	}
	env.DownloadBinaryAssets = true
	env.BinaryAssetsDirectory = binaryAssetsDir
	// Pin to the K8s minor version used for local/CI testing (KUBE_VERSION in
	// Makefile). Without this, controller-runtime downloads whatever is newest
	// in the release index, which can silently pick up a breaking kube-apiserver
	// version. Accepts minor ("1.36") or full semver ("1.36.1"); empty falls
	// back to latest.
	env.DownloadBinaryAssetsVersion = os.Getenv("ENVTEST_K8S_VERSION")
	// In sandbox environments the network namespace has no default route, so
	// kube-apiserver cannot auto-detect its advertise address. Set it explicitly.
	// kube-apiserver 1.37+ rejects loopback addresses for the lease endpoint
	// reconciler, so disable reconciliation entirely (appropriate for tests).
	env.ControlPlane.GetAPIServer().Configure().Set("advertise-address", "127.0.0.1")
	env.ControlPlane.GetAPIServer().Configure().Set("endpoint-reconciler-type", "none")

	if binaryAssetsDir != "" {
		unlock, lockErr := lockBinaryAssetsDirectory(binaryAssetsDir)
		if lockErr != nil {
			fmt.Printf("starting without the envtest binary assets lock: %v\n", lockErr)
		} else {
			defer unlock()
		}
	}

	cfg, err := env.Start()
	if err != nil {
		return nil, fmt.Errorf("failed to start testEnv: %w", err)
	}

	k8sClient, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("failed to setup a Kubernetes client: %w", err)
	}

	return &Environment{
		Env:    env,
		Config: cfg,
		Client: k8sClient,
	}, nil
}

// lockBinaryAssetsDirectory takes an exclusive file lock in dir and returns a
// function that releases it. envtest writes downloaded binaries into dir in
// place and uses any file it finds there, so processes that share dir must not
// start at the same time: one could run a kube-apiserver that another is still
// writing ("text file busy").
func lockBinaryAssetsDirectory(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("failed to create envtest binary assets directory %s: %w", dir, err)
	}
	lock := flock.New(filepath.Join(dir, ".lock"))
	if err := lock.Lock(); err != nil {
		return nil, fmt.Errorf("failed to lock envtest binary assets directory %s: %w", dir, err)
	}
	return func() { _ = lock.Unlock() }, nil
}

// Stop stops the test environment and returns any error.
func (e *Environment) Stop() error {
	if err := e.Env.Stop(); err != nil {
		return fmt.Errorf("failed to stop testEnv: %w", err)
	}
	return nil
}

// NewWebhookManager creates a controller-runtime Manager configured to serve
// the webhook server described by opts. Metrics are disabled (BindAddress "0")
// and leader election is turned off, which is appropriate for test environments.
func NewWebhookManager(cfg *rest.Config, scheme *runtime.Scheme, opts *ctrlenvtest.WebhookInstallOptions) (ctrl.Manager, error) {
	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme:         scheme,
		LeaderElection: false,
		WebhookServer: webhook.NewServer(webhook.Options{
			Host:    opts.LocalServingHost,
			Port:    opts.LocalServingPort,
			CertDir: opts.LocalServingCertDir,
		}),
		Metrics: metricsserver.Options{
			BindAddress: "0",
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create webhook manager: %w", err)
	}
	return mgr, nil
}

// RunWebhookServer starts mgr in a background goroutine and blocks until the
// embedded webhook server is ready to accept TLS connections.
func RunWebhookServer(ctx context.Context, mgr ctrl.Manager, opts *ctrlenvtest.WebhookInstallOptions) error {
	go func() {
		if err := mgr.Start(ctx); err != nil {
			fmt.Printf("failed to start manager: %v\n", err)
		}
	}()

	addrPort := fmt.Sprintf("%s:%d", opts.LocalServingHost, opts.LocalServingPort)
	dialer := &net.Dialer{Timeout: time.Second}

	return retry.OnError(wait.Backoff{
		Steps:    20,
		Duration: 10 * time.Millisecond,
		Factor:   1.5,
		Jitter:   0.1,
		Cap:      30 * time.Second,
	}, func(error) bool {
		return true
	}, func() error {
		tlsDialer := &tls.Dialer{
			NetDialer: dialer,
			Config:    &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
		}
		conn, tlsErr := tlsDialer.DialContext(ctx, "tcp", addrPort)
		if tlsErr != nil {
			return tlsErr
		}
		_ = conn.Close()
		return nil
	})
}
