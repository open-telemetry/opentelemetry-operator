// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package featuregate

import (
	"flag"
	"fmt"

	"go.opentelemetry.io/collector/featuregate"
)

const (
	FeatureGatesFlag = "feature-gates"
)

var (
	// EnableCertManagerAvailabilityWatcher enables cert-manager availability checks after startup.
	EnableCertManagerAvailabilityWatcher = featuregate.GlobalRegistry().MustRegister(
		"operator.certmanager.availabilitywatcher",
		featuregate.StageBeta,
		featuregate.WithRegisterDescription("rechecks cert-manager availability, updating standalone webhooks and restarting controllers on changes"),
		featuregate.WithRegisterFromVersion("v0.163.0"),
	)
	// SetGolangFlags is the feature gate that enables automatically setting GOMEMLIMIT and GOMAXPROCS for the
	// collector, bridge, and target allocator.
	SetGolangFlags = featuregate.GlobalRegistry().MustRegister(
		"operator.golang.flags",
		featuregate.StageStable,
		featuregate.WithRegisterDescription("enables feature to set GOMEMLIMIT and GOMAXPROCS automatically"),
		featuregate.WithRegisterFromVersion("v0.100.0"),
		featuregate.WithRegisterToVersion("v0.160.0"),
	)
	// EnableTargetAllocatorFallbackStrategy is the feature gate that enables consistent-hashing as the fallback
	// strategy for allocation strategies that might not assign all jobs (per-node).
	EnableTargetAllocatorFallbackStrategy = featuregate.GlobalRegistry().MustRegister(
		"operator.targetallocator.fallbackstrategy",
		featuregate.StageAlpha,
		featuregate.WithRegisterDescription("enables fallback allocation strategy for the target allocator"),
		featuregate.WithRegisterFromVersion("v0.114.0"),
	)
	// EnableTargetAllocatorTargetsRemainingAttributes is the feature gate that enables the
	// targetallocator.targetsremainingattributes feature gate on the target allocator.
	EnableTargetAllocatorTargetsRemainingAttributes = featuregate.GlobalRegistry().MustRegister(
		"operator.targetallocator.targetsremainingattributes",
		featuregate.StageAlpha,
		featuregate.WithRegisterDescription("enables the target allocator to record the opentelemetry_allocator_targets_remaining metric with job.name and k8s.namespace.name attributes"),
		featuregate.WithRegisterFromVersion("v0.163.0"),
		featuregate.WithRegisterReferenceURL("https://github.com/open-telemetry/opentelemetry-operator/issues/4637"),
	)
	// EnableOperatorNetworkPolicy is the feature gate that enables the operator to create network policies for the operator.
	EnableOperatorNetworkPolicy = featuregate.GlobalRegistry().MustRegister(
		"operator.networkpolicy",
		featuregate.StageAlpha,
		featuregate.WithRegisterDescription("enables the operator to create network policies for the operator"),
		featuregate.WithRegisterFromVersion("v0.132.0"),
	)
	// EnableOperandNetworkPolicy is the feature gate that enables the operator to create network policies for the collector.
	EnableOperandNetworkPolicy = featuregate.GlobalRegistry().MustRegister(
		"operand.networkpolicy",
		featuregate.StageAlpha,
		featuregate.WithRegisterDescription("enables the operator to create network policies for operands,  collector and target allocator are supported"),
		featuregate.WithRegisterFromVersion("v0.132.0"),
	)
	// EnableClusterObservability is the feature gate that enables the ClusterObservability controller.
	EnableClusterObservability = featuregate.GlobalRegistry().MustRegister(
		"operator.clusterobservability",
		featuregate.StageAlpha,
		featuregate.WithRegisterDescription("enables the ClusterObservability controller for managed observability deployment"),
		featuregate.WithRegisterFromVersion("v0.134.0"),
	)
	// EnableInstrumentationInjector is the feature gate that activates .NET auto-instrumentation via the
	// opentelemetry-injector (https://github.com/open-telemetry/opentelemetry-injector) instead of setting
	// the CORECLR_*/DOTNET_* environment variables on containers. The injector shared object ships in the
	// .NET auto-instrumentation image and is loaded into application processes via LD_PRELOAD.
	// See open-telemetry/opentelemetry-operator#2375.
	EnableInstrumentationInjector = featuregate.GlobalRegistry().MustRegister(
		"operator.autoinstrumentation.injector",
		featuregate.StageAlpha,
		featuregate.WithRegisterDescription("use the opentelemetry-injector LD_PRELOAD object to activate auto-instrumentation instead of setting runtime-specific environment variables directly (currently .NET only)"),
		featuregate.WithRegisterFromVersion("v0.166.0"),
	)
	// UseCollectorDefaultTelemetryShape, when enabled (stable, always on), makes
	// the operator-injected Prometheus telemetry reader use collector defaults
	// for without_type_suffix, without_units, and without_scope_info — metric
	// names emitted by operator-managed collectors no longer carry type
	// suffixes, units, or scope_info. Users wanting the pre-v0.154.0 metric name
	// shape must explicitly set all three to false under spec.config.service.telemetry.
	// See open-telemetry/opentelemetry-operator#5075.
	UseCollectorDefaultTelemetryShape = featuregate.GlobalRegistry().MustRegister(
		"operator.collector.usedefaulttelemetryshape",
		featuregate.StageStable,
		featuregate.WithRegisterDescription("when enabled, the operator-injected Prometheus telemetry reader uses collector defaults for without_type_suffix/without_units/without_scope_info. Users wanting the pre-v0.154.0 metric name shape must explicitly set all three to false in the collector configuration."),
		featuregate.WithRegisterFromVersion("v0.152.0"),
		featuregate.WithRegisterToVersion("v0.160.0"),
	)
)

// Flags creates a new FlagSet that represents the available featuregate flags using the supplied featuregate registry.
func Flags(reg *featuregate.Registry) *flag.FlagSet {
	flagSet := new(flag.FlagSet)
	reg.RegisterFlags(flagSet)
	return flagSet
}

// ApplyFeatureGateOverrides applies feature gate configuration from a comma-separated string.
// Format matches CLI flag: "gate1,gate2,-gate3" where - prefix disables the gate.
// This is needed because feature gates are stored in GlobalRegistry(), not in Config struct.
func ApplyFeatureGateOverrides(gates string) error {
	if gates == "" {
		return nil
	}

	// Create temporary FlagSet to apply feature gates
	fs := flag.NewFlagSet("config-overrides", flag.ContinueOnError)
	reg := featuregate.GlobalRegistry()
	reg.RegisterFlags(fs)

	// Apply the gates string to the global registry
	if err := fs.Set(FeatureGatesFlag, gates); err != nil {
		return fmt.Errorf("failed to apply feature gates: %w", err)
	}

	return nil
}
