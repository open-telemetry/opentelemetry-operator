// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	opampagent "github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/agent"
	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/config"
	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/healthcheck"
	bridgemanager "github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/manager"
	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/operator"
	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/proxy"
	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/standalone"
)

func main() {
	l := config.GetLogger()

	cfg, configLoadErr := config.Load(l, os.Args)
	if configLoadErr != nil {
		l.Error(configLoadErr, "Unable to load configuration")
		os.Exit(1)
	}
	l.Info("Starting the Remote Configuration service", "mode", cfg.Mode)

	kubeClient, kubeErr := cfg.GetKubernetesClient()
	if kubeErr != nil {
		l.Error(kubeErr, "Couldn't create kubernetes client")
		os.Exit(1)
	}
	// signalCtx is cancelled on interrupt, which stops the informer goroutine.
	signalCtx, cancelSignal := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancelSignal()

	clusterID, clusterIDErr := getClusterID(signalCtx, kubeClient)
	if clusterIDErr != nil {
		l.Error(clusterIDErr, "Couldn't resolve cluster ID")
		os.Exit(1)
	}

	options := commonManagerOptions(l, cfg, kubeClient)
	if cfg.IsStandaloneMode() {
		options = append(options, standaloneManagerOptions(l, cfg, kubeClient, clusterID)...)
	} else {
		operatorOptions, err := operatorManagerOptions(signalCtx, l, cfg, kubeClient)
		if err != nil {
			l.Error(err, "Cannot configure Operator-mode OpAMP bridge")
			os.Exit(1)
		}
		options = append(options, operatorOptions...)
	}
	manager, err := bridgemanager.New(options...)
	if err != nil {
		l.Error(err, "Cannot configure OpAMP bridge")
		os.Exit(1)
	}
	if err := manager.Start(signalCtx); err != nil {
		l.Error(err, "Cannot start OpAMP bridge")
		os.Exit(1)
	}
	<-signalCtx.Done()
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	manager.Shutdown(shutdownCtx)
}

func commonManagerOptions(log logr.Logger, cfg *config.Config, c client.Client) []bridgemanager.Option {
	return []bridgemanager.Option{
		bridgemanager.WithLogger(log),
		bridgemanager.WithHealthServer(healthcheck.NewServer(log.WithName("healthcheck"), cfg.HealthListenAddr)),
		bridgemanager.WithPermissionReviewClient(c),
	}
}

func getClusterID(ctx context.Context, c client.Client) (string, error) {
	namespace := &corev1.Namespace{}
	if err := c.Get(ctx, client.ObjectKey{Name: "kube-system"}, namespace); err != nil {
		return "", err
	}
	if namespace.UID == "" {
		return "", errors.New("kube-system namespace has empty UID")
	}
	return string(namespace.UID), nil
}

func standaloneManagerOptions(log logr.Logger, cfg *config.Config, c client.Client, clusterID string) []bridgemanager.Option {
	runtimes := make([]bridgemanager.Runtime, 0, len(cfg.Standalone.Agents))
	standaloneClient := standalone.NewClient(log.WithName("client"), c, cfg.GetRestConfig(), func() {
		for _, runtime := range runtimes {
			if err := runtime.Client.UpdateEffectiveConfig(context.Background()); err != nil {
				log.Error(err, "failed to update effective config", "agent", runtime.Name)
			}
		}
	}, cfg.Standalone.Agents...)
	for _, configuredAgent := range cfg.Standalone.Agents {
		agentCfg := config.NewStandaloneAgentConfig(cfg, configuredAgent, clusterID)
		opampClient := agentCfg.CreateClient()
		applier := standaloneClient.ScopedApplier(configuredAgent)
		opampAgent := opampagent.NewAgent(log.WithName(configuredAgent.WorkloadRef.Name), applier, agentCfg, opampClient, proxy.NoopServer{})
		standaloneClient.RegisterHealthUpdater(configuredAgent, opampAgent.UpdateHealth)
		runtimes = append(runtimes, bridgemanager.Runtime{
			Name:       configuredAgent.WorkloadRef.Name,
			Client:     opampClient,
			OpAMPAgent: opampAgent,
		})
	}
	return []bridgemanager.Option{
		bridgemanager.WithRuntimes(runtimes),
		bridgemanager.WithKubernetesClient(standaloneClient),
		bridgemanager.WithRequiredPermissions(func() ([]config.Permission, error) {
			return standalone.ListRequiredPermissions(cfg.Standalone.Agents, cfg.RemoteConfigEnabled())
		}),
	}
}

func operatorManagerOptions(ctx context.Context, log logr.Logger, cfg *config.Config, c client.Client) ([]bridgemanager.Option, error) {
	healthCache, err := newOperatorHealthCache(ctx, log, cfg, c)
	if err != nil {
		return nil, err
	}
	var clientOptions []operator.ClientOption
	var managerOptions []bridgemanager.Option
	if healthCache != nil {
		clientOptions = append(clientOptions, operator.WithHealthReader(healthCache.Reader()))
		managerOptions = append(managerOptions, bridgemanager.WithHealthCache(healthCache))
	}
	opampClient := cfg.CreateClient()
	applier := operator.NewClient(cfg.Name, log.WithName("operator-client"), c, cfg.GetComponentsAllowed(), clientOptions...)
	opampProxy := proxy.NewOpAMPProxy(log.WithName("server"), cfg.ListenAddr)
	opampAgent := opampagent.NewAgent(log.WithName("agent"), applier, cfg, opampClient, opampProxy)
	return append(managerOptions,
		bridgemanager.WithOpAMPProxy(opampProxy),
		bridgemanager.WithRequiredPermissions(cfg.OperatorPermissions),
		bridgemanager.WithRuntimes([]bridgemanager.Runtime{
			{
				Name:       cfg.Name,
				Client:     opampClient,
				OpAMPAgent: opampAgent,
			},
		}),
	), nil
}

func newOperatorHealthCache(ctx context.Context, log logr.Logger, cfg *config.Config, c client.Client) (*operator.HealthCache, error) {
	if err := bridgemanager.CheckPermissions(ctx, c, config.OperatorHealthCachePermissions()); err != nil {
		log.Info("Using live Kubernetes reads for OpAMP health because watch permissions could not be verified", "reason", err.Error())
		return nil, nil
	}
	return operator.NewHealthCache(log.WithName("health-cache"), cfg.GetRestConfig(), c)
}
