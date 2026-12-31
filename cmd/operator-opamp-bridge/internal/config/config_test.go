// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/google/uuid"
	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/open-telemetry/opamp-go/signing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/internal/version"
)

func TestConfigLoadPriority(t *testing.T) {
	t.Run("default values when nothing is set except config yaml", func(t *testing.T) {
		args := []string{
			"--" + configFilePathFlagName + "=./testdata/agent.yaml",
			"--" + kubeConfigPathFlagName + "=./testdata/kubeconfig.yaml",
		}
		cfg, err := Load(GetLogger(), args)

		assert.NoError(t, err)
		assert.Equal(t, defaultServerListenAddr, cfg.ListenAddr, "use default value")
		assert.Equal(t, defaultHealthListenAddr, cfg.HealthListenAddr, "use default value")
		assert.Equal(t, defaultHeartbeatInterval, cfg.HeartbeatInterval, "use default value")
		assert.Equal(t, opampBridgeName, cfg.Name, "use default value")
	})
	t.Run("command-line has priority over config file for time.Duration values", func(t *testing.T) {
		args := []string{
			"--" + configFilePathFlagName + "=./testdata/agenthttpbasic.yaml",
			"--" + kubeConfigPathFlagName + "=./testdata/kubeconfig.yaml",
			"--" + heartbeatIntervalFlagName + "=10s",
		}
		cfg, err := Load(GetLogger(), args)

		assert.NoError(t, err)
		assert.Equal(t, defaultServerListenAddr, cfg.ListenAddr, "use default value")
		assert.Equal(t, defaultHealthListenAddr, cfg.HealthListenAddr, "use default value")
		assert.Equal(t, 10*time.Second, cfg.HeartbeatInterval, "command-line priority is higher than config, overwrite time.Duration value")
		assert.Equal(t, "http-test-bridge", cfg.Name, "config file priority is higher than default string value")
	})

	t.Run("command-line has priority over config file for string values", func(t *testing.T) {
		testOpAMPBridgeName := "opamp-bridge-name-test"
		args := []string{
			"--" + configFilePathFlagName + "=./testdata/agenthttpbasic.yaml",
			"--" + kubeConfigPathFlagName + "=./testdata/kubeconfig.yaml",
			"--" + nameFlagName + "=" + testOpAMPBridgeName,
			"--" + healthListenAddrFlagName + "=:8082",
		}
		cfg, err := Load(GetLogger(), args)

		assert.NoError(t, err)
		assert.Equal(t, defaultServerListenAddr, cfg.ListenAddr, "use default value")
		assert.Equal(t, ":8082", cfg.HealthListenAddr, "command-line priority is higher than config, overwrite health address")
		assert.Equal(t, 45*time.Second, cfg.HeartbeatInterval, "config file priority is higher than default time.Duration value")
		assert.Equal(t, testOpAMPBridgeName, cfg.Name, "command-line priority is higher than config, overwrite string value")
	})
}

func TestLoadValidatesProxyConfig(t *testing.T) {
	tests := []struct {
		name          string
		proxyConfig   string
		wantErr       bool
		wantErrSubstr string
	}{
		{
			name: "accepts HTTP proxy headers",
			proxyConfig: `
proxy:
  url: http://proxy.example.com:8080
  headers:
    Proxy-Authorization: Basic proxy-token
`,
		},
		{
			name: "accepts SOCKS proxy URL auth without headers",
			proxyConfig: `
proxy:
  url: socks5://user:pass@proxy.example.com:1080
`,
		},
		{
			name: "rejects SOCKS proxy headers",
			proxyConfig: `
proxy:
  url: socks5://proxy.example.com:1080
  headers:
    Proxy-Authorization: Basic proxy-token
`,
			wantErr:       true,
			wantErrSubstr: "proxy.headers cannot be used with",
		},
		{
			name: "rejects headers without proxy URL",
			proxyConfig: `
proxy:
  headers:
    Proxy-Authorization: Basic proxy-token
`,
			wantErr:       true,
			wantErrSubstr: "proxy.headers requires proxy.url",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configFile := filepath.Join(t.TempDir(), "config.yaml")
			require.NoError(t, os.WriteFile(configFile, []byte(`
endpoint: ws://127.0.0.1:4320/v1/opamp
capabilities:
  ReportsHealth: true
`+tt.proxyConfig), 0o600))

			_, err := Load(GetLogger(), []string{
				"--" + configFilePathFlagName + "=" + configFile,
				"--" + kubeConfigPathFlagName + "=./testdata/kubeconfig.yaml",
			})
			if tt.wantErr {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErrSubstr)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestLoadFromFileHealthListenAddr(t *testing.T) {
	cfg := NewConfig(logr.Discard())
	configFile := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte(`
endpoint: ws://127.0.0.1:4320/v1/opamp
healthListenAddr: ":9090"
capabilities:
  ReportsHealth: true
`), 0o600))

	require.NoError(t, LoadFromFile(cfg, configFile))

	assert.Equal(t, ":9090", cfg.HealthListenAddr)
	assert.Equal(t, defaultServerListenAddr, cfg.ListenAddr)
}

func TestLoadFromFile(t *testing.T) {
	type args struct {
		file         string
		envVariables map[string]string
	}
	instanceId := uuid.New()
	tests := []struct {
		name    string
		args    args
		want    *Config
		needErr bool
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name: "base case",
			args: args{
				file: "./testdata/agent.yaml",
			},
			want: &Config{
				instanceId:         instanceId,
				RootLogger:         logr.Discard(),
				ListenAddr:         defaultServerListenAddr,
				HealthListenAddr:   defaultHealthListenAddr,
				KubeConfigFilePath: defaultKubeConfigPath,
				Endpoint:           "ws://127.0.0.1:4320/v1/opamp",
				HeartbeatInterval:  defaultHeartbeatInterval,
				Name:               opampBridgeName,
				Mode:               defaultMode,
				Capabilities: map[Capability]bool{
					AcceptsRemoteConfig:            true,
					ReportsEffectiveConfig:         true,
					ReportsOwnTraces:               true,
					ReportsOwnMetrics:              true,
					ReportsOwnLogs:                 true,
					AcceptsOpAMPConnectionSettings: true,
					AcceptsOtherConnectionSettings: true,
					AcceptsRestartCommand:          true,
					ReportsHealth:                  true,
					ReportsRemoteConfig:            true,
					AcceptsPackages:                false,
					ReportsPackageStatuses:         false,
				},
			},
			needErr: false,
			wantErr: assert.NoError,
		},
		{
			name: "http base case",
			args: args{
				file: "./testdata/agenthttpbasic.yaml",
			},
			want: &Config{
				instanceId:         instanceId,
				RootLogger:         logr.Discard(),
				Endpoint:           "http://127.0.0.1:4320/v1/opamp",
				ListenAddr:         defaultServerListenAddr,
				HealthListenAddr:   defaultHealthListenAddr,
				KubeConfigFilePath: defaultKubeConfigPath,
				HeartbeatInterval:  45 * time.Second,
				Name:               "http-test-bridge",
				Mode:               defaultMode,
				Capabilities: map[Capability]bool{
					AcceptsRemoteConfig:            true,
					ReportsEffectiveConfig:         true,
					ReportsOwnTraces:               true,
					ReportsOwnMetrics:              true,
					ReportsOwnLogs:                 true,
					AcceptsOpAMPConnectionSettings: true,
					AcceptsOtherConnectionSettings: true,
					AcceptsRestartCommand:          true,
					ReportsHealth:                  true,
					ReportsRemoteConfig:            true,
					AcceptsPackages:                false,
					ReportsPackageStatuses:         false,
				},
			},
			needErr: false,
			wantErr: assert.NoError,
		},
		{
			name: "basic components allowed",
			args: args{
				file: "./testdata/agentbasiccomponentsallowed.yaml",
			},
			want: &Config{
				instanceId:         instanceId,
				RootLogger:         logr.Discard(),
				Endpoint:           "ws://127.0.0.1:4320/v1/opamp",
				ListenAddr:         defaultServerListenAddr,
				HealthListenAddr:   defaultHealthListenAddr,
				KubeConfigFilePath: defaultKubeConfigPath,
				HeartbeatInterval:  defaultHeartbeatInterval,
				Name:               opampBridgeName,
				Mode:               defaultMode,
				Capabilities: map[Capability]bool{
					AcceptsRemoteConfig:            true,
					ReportsEffectiveConfig:         true,
					ReportsOwnTraces:               true,
					ReportsOwnMetrics:              true,
					ReportsOwnLogs:                 true,
					AcceptsOpAMPConnectionSettings: true,
					AcceptsOtherConnectionSettings: true,
					AcceptsRestartCommand:          true,
					ReportsHealth:                  true,
					ReportsRemoteConfig:            true,
					AcceptsPackages:                false,
					ReportsPackageStatuses:         false,
				},
				ComponentsAllowed: map[string][]string{
					"receivers": {
						"otlp",
					},
					"processors": {
						"memory_limiter",
						"batch",
					},
					"exporters": {
						"debug",
					},
				},
			},
			needErr: false,
			wantErr: assert.NoError,
		},
		{
			name: "bad configuration",
			args: args{
				file: "./testdata/agentbadconf.yaml",
			},
			want:    &Config{},
			needErr: true,
			wantErr: func(t assert.TestingT, err error, i ...any) bool {
				if err == nil {
					return assert.Fail(t, "expected YAML error, got nil", i...)
				}
				msg := err.Error()
				if !strings.Contains(msg, "error unmarshaling YAML") {
					return assert.Fail(t, fmt.Sprintf("unexpected error %q", msg), i...)
				}
				return true
			},
		},
		{
			name: "base case with headers",
			args: args{
				file: "./testdata/agentwithheaders.yaml",
				envVariables: map[string]string{
					"MY_ENV_VAR_1": "my-env-variable-1-value",
					"MY_ENV_VAR_2": "my-env-variable-2-value",
				},
			},
			want: &Config{
				instanceId: instanceId,
				RootLogger: logr.Discard(),
				Endpoint:   "ws://127.0.0.1:4320/v1/opamp",
				Headers: map[string]string{
					"authentication":    "access-12345-token",
					"my-header-key":     "my-header-value",
					"my-env-variable-1": "my-env-variable-1-value",
					"my-env-variable-2": "my-env-variable-2-value",
				},
				ListenAddr:         defaultServerListenAddr,
				HealthListenAddr:   defaultHealthListenAddr,
				KubeConfigFilePath: defaultKubeConfigPath,
				HeartbeatInterval:  defaultHeartbeatInterval,
				Name:               opampBridgeName,
				Mode:               defaultMode,
				Capabilities: map[Capability]bool{
					AcceptsRemoteConfig:            true,
					ReportsEffectiveConfig:         true,
					ReportsOwnTraces:               true,
					ReportsOwnMetrics:              true,
					ReportsOwnLogs:                 true,
					AcceptsOpAMPConnectionSettings: true,
					AcceptsOtherConnectionSettings: true,
					AcceptsRestartCommand:          true,
					ReportsHealth:                  true,
					ReportsRemoteConfig:            true,
					AcceptsPackages:                false,
					ReportsPackageStatuses:         false,
				},
			},
			needErr: false,
			wantErr: assert.NoError,
		},
		{
			name: "base case with proxy",
			args: args{
				file: "./testdata/agentwithproxy.yaml",
				envVariables: map[string]string{
					"PROXY_AUTH_HEADER": "Basic proxy-token",
				},
			},
			want: &Config{
				instanceId:         instanceId,
				RootLogger:         logr.Discard(),
				Endpoint:           "ws://127.0.0.1:4320/v1/opamp",
				ListenAddr:         defaultServerListenAddr,
				HealthListenAddr:   defaultHealthListenAddr,
				KubeConfigFilePath: defaultKubeConfigPath,
				HeartbeatInterval:  defaultHeartbeatInterval,
				Name:               opampBridgeName,
				Mode:               defaultMode,
				Proxy: &ProxyConfig{
					URL: "http://proxy.example.com:8080",
					Headers: Headers{
						"Proxy-Authorization": "Basic proxy-token",
					},
				},
				Capabilities: map[Capability]bool{
					AcceptsRemoteConfig:            true,
					ReportsEffectiveConfig:         true,
					ReportsOwnTraces:               true,
					ReportsOwnMetrics:              true,
					ReportsOwnLogs:                 true,
					AcceptsOpAMPConnectionSettings: true,
					AcceptsOtherConnectionSettings: true,
					AcceptsRestartCommand:          true,
					ReportsHealth:                  true,
					ReportsRemoteConfig:            true,
					AcceptsPackages:                false,
					ReportsPackageStatuses:         false,
				},
			},
			needErr: false,
			wantErr: assert.NoError,
		},
		{
			name: "base case with nonidentify attributes",
			args: args{
				file: "./testdata/agentwithdescription.yaml",
				envVariables: map[string]string{
					"MY_ENV_VAR_1": "my-env-variable-1-value",
					"MY_ENV_VAR_2": "my-env-variable-2-value",
				},
			},
			want: &Config{
				instanceId: instanceId,
				RootLogger: logr.Discard(),
				Endpoint:   "ws://127.0.0.1:4320/v1/opamp",
				AgentDescription: AgentDescription{
					NonIdentifyingAttributes: map[string]string{
						"custom.attribute": "custom-value",
					},
				},
				ListenAddr:         defaultServerListenAddr,
				HealthListenAddr:   defaultHealthListenAddr,
				KubeConfigFilePath: defaultKubeConfigPath,
				HeartbeatInterval:  defaultHeartbeatInterval,
				Name:               opampBridgeName,
				Mode:               defaultMode,
				Capabilities: map[Capability]bool{
					AcceptsRemoteConfig:            true,
					ReportsEffectiveConfig:         true,
					ReportsOwnTraces:               true,
					ReportsOwnMetrics:              true,
					ReportsOwnLogs:                 true,
					AcceptsOpAMPConnectionSettings: true,
					AcceptsOtherConnectionSettings: true,
					AcceptsRestartCommand:          true,
					ReportsHealth:                  true,
					ReportsRemoteConfig:            true,
					AcceptsPackages:                false,
					ReportsPackageStatuses:         false,
				},
			},
			needErr: false,
			wantErr: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.args.envVariables != nil {
				for key, value := range tt.args.envVariables {
					t.Setenv(key, value)
				}
			}
			got := NewConfig(logr.Discard())
			err := LoadFromFile(got, tt.args.file)
			if tt.needErr {
				_ = tt.wantErr(t, err, fmt.Sprintf("Load(%v)", tt.args.file))
				return
			}
			got.instanceId = tt.want.instanceId
			got.ClusterConfig = tt.want.ClusterConfig
			got.RootLogger = tt.want.RootLogger
			assert.Equalf(t, tt.want, got, "Load(%v)", tt.args.file)
		})
	}
}

func TestLoadFromFileRejectsDuplicateStandaloneConfigKeys(t *testing.T) {
	cfg := []byte(`
mode: standalone
standalone:
  agents:
    - namespace: default
      type: otel-collector
      workloadRef:
        apiVersion: apps/v1
        kind: Deployment
        name: collector
      config:
        collector:
          kind: configmap
          name: collector-config
          key: collector.yaml
        collector:
          kind: configmap
          name: other-config
          key: other.yaml
`)
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(configPath, cfg, 0o600))

	err := LoadFromFile(NewConfig(logr.Discard()), configPath)
	require.Error(t, err)
	assert.ErrorContains(t, err, `mapping key "collector" already defined`)
}

func TestLoadFromFileStandaloneAgentDescription(t *testing.T) {
	cfg := []byte(`
mode: standalone
endpoint: ws://127.0.0.1:4320/v1/opamp
standalone:
  agents:
    - namespace: default
      type: otel-collector
      description:
        non_identifying_attributes:
          cluster: production
          region: us-east
      workloadRef:
        apiVersion: apps/v1
        kind: Deployment
        name: collector
      config:
        collector:
          kind: configmap
          name: collector-config
          key: collector.yaml
`)
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(configPath, cfg, 0o600))

	got := NewConfig(logr.Discard())
	err := LoadFromFile(got, configPath)

	require.NoError(t, err)
	require.Len(t, got.Standalone.Agents, 1)
	assert.Equal(t, map[string]string{
		"cluster": "production",
		"region":  "us-east",
	}, got.Standalone.Agents[0].Description.NonIdentifyingAttributes)
}

func TestGetDescription(t *testing.T) {
	got := NewConfig(logr.Discard())
	instanceId := uuid.New()
	got.instanceId = instanceId
	err := LoadFromFile(got, "./testdata/agentwithdescription.yaml")
	require.NoError(t, err, fmt.Sprintf("Load(%v)", "./testdata/agentwithdescription.yaml"))
	desc := got.GetDescription()
	assert.Len(t, desc.IdentifyingAttributes, 3)
	assert.Contains(t, desc.IdentifyingAttributes, &protobufs.KeyValue{Key: "service.instance.id", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: instanceId.String()},
	}})
	assert.Contains(t, desc.IdentifyingAttributes, &protobufs.KeyValue{Key: "service.version", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: version.OperatorOpAMPBridge()},
	}})
	assert.Len(t, desc.NonIdentifyingAttributes, 4)
	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: "custom.attribute", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: "custom-value"},
	}})
	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: bridgeAttributeKey, Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: operatorMode},
	}})
}

func TestGetDescriptionNoneSet(t *testing.T) {
	got := NewConfig(logr.Discard())
	instanceId := uuid.New()
	got.instanceId = instanceId
	err := LoadFromFile(got, "./testdata/agent.yaml")
	require.NoError(t, err, fmt.Sprintf("Load(%v)", "./testdata/agent.yaml"))
	desc := got.GetDescription()
	assert.Len(t, desc.IdentifyingAttributes, 3)
	assert.Contains(t, desc.IdentifyingAttributes, &protobufs.KeyValue{Key: "service.instance.id", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: instanceId.String()},
	}})
	assert.Contains(t, desc.IdentifyingAttributes, &protobufs.KeyValue{Key: "service.version", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: version.OperatorOpAMPBridge()},
	}})
	assert.Len(t, desc.NonIdentifyingAttributes, 3)
	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: bridgeAttributeKey, Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: operatorMode},
	}})
}

func TestGetDescriptionBridgeAttributeCannotBeOverridden(t *testing.T) {
	got := NewConfig(logr.Discard())
	got.AgentDescription.NonIdentifyingAttributes = map[string]string{
		bridgeAttributeKey: "false",
	}

	desc := got.GetDescription()

	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: bridgeAttributeKey, Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: operatorMode},
	}})
	assert.NotContains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: bridgeAttributeKey, Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: "false"},
	}})
}

func TestNewConfigSetsDefaultMode(t *testing.T) {
	cfg := NewConfig(logr.Discard())
	assert.Equal(t, operatorMode, cfg.Mode, "NewConfig should seed Mode with the documented default so logs/state match the flag default")
	assert.False(t, cfg.IsStandaloneMode())
}

func TestValidateRejectsUnknownMode(t *testing.T) {
	t.Run("typo on mode is rejected", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Mode = "standlon"
		err := cfg.Validate()
		require.Error(t, err)
		assert.ErrorContains(t, err, `invalid mode "standlon"`)
	})

	t.Run("case-sensitive mode is rejected", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Mode = "Standalone"
		err := cfg.Validate()
		require.Error(t, err)
		assert.ErrorContains(t, err, `invalid mode "Standalone"`)
	})

	t.Run("operator mode validates without error", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Mode = operatorMode
		assert.NoError(t, cfg.Validate())
	})

	t.Run("empty mode is normalized to the documented default", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Mode = ""
		require.NoError(t, cfg.Validate())
		assert.Equal(t, operatorMode, cfg.Mode)
	})

	t.Run("invalid mode does not fall through to operator behavior", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Mode = "standlon"
		cfg.Standalone = StandaloneConfig{Agents: []StandaloneAgentConfig{}}
		// Previously, an unknown mode would short-circuit Validate() at the
		// `IsStandaloneMode()` guard, silently behaving as operator. Make sure
		// the error is surfaced instead.
		err := cfg.Validate()
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "standalone mode requires at least one configured agent")
	})
}

func TestValidateProxyConfig(t *testing.T) {
	t.Run("accepts HTTP proxy with headers", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Proxy = &ProxyConfig{
			URL:     "http://proxy.example.com:8080",
			Headers: Headers{"Proxy-Authorization": "Basic proxy-token"},
		}

		assert.NoError(t, cfg.Validate())
	})

	t.Run("accepts SOCKS proxy without headers", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Proxy = &ProxyConfig{
			URL: "socks5://user:pass@proxy.example.com:1080",
		}

		assert.NoError(t, cfg.Validate())
	})

	t.Run("accepts proxy URL without scheme as HTTP", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Proxy = &ProxyConfig{
			URL:     "proxy.example.com:8080",
			Headers: Headers{"Proxy-Authorization": "Basic proxy-token"},
		}

		assert.NoError(t, cfg.Validate())
	})

	t.Run("rejects SOCKS proxy with headers", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Proxy = &ProxyConfig{
			URL:     "socks5://proxy.example.com:1080",
			Headers: Headers{"Proxy-Authorization": "Basic proxy-token"},
		}

		err := cfg.Validate()
		require.Error(t, err)
		assert.ErrorContains(t, err, "proxy.headers cannot be used with")
		assert.ErrorContains(t, err, "use URL userinfo for SOCKS")
	})

	t.Run("rejects headers without proxy URL", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.Proxy = &ProxyConfig{
			Headers: Headers{"Proxy-Authorization": "Basic proxy-token"},
		}

		err := cfg.Validate()
		require.Error(t, err)
		assert.ErrorContains(t, err, "proxy.headers requires proxy.url")
	})
}

func TestNewStandaloneAgentConfigUsesWorkloadRefNameAsHostName(t *testing.T) {
	cfg := NewConfig(logr.Discard())
	cfg.Mode = standaloneMode
	cfg.Headers = Headers{"x-test-header": "header-value"}
	cfg.Proxy = &ProxyConfig{
		URL:     "http://proxy.example.com:8080",
		Headers: Headers{"Proxy-Authorization": "proxy-token"},
	}
	cfg.Capabilities = map[Capability]bool{AcceptsRemoteConfig: true}
	cfg.ComponentsAllowed = map[string][]string{"receivers": {"otlp"}}
	cfg.AgentDescription.NonIdentifyingAttributes = map[string]string{"environment": "test"}

	agentCfg := NewStandaloneAgentConfig(cfg, StandaloneAgentConfig{
		Namespace: "default",
		Type:      "otel-collector",
		WorkloadRef: StandaloneWorkloadRef{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
			Name:       "collector-workload",
		},
	}, "test-cluster-id")

	desc := agentCfg.GetDescription()
	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: "host.name", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: "collector-workload"},
	}})
	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: bridgeAttributeKey, Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: standaloneMode},
	}})
	assert.NotContains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: "host.name", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: hostname},
	}})

	agentCfg.Headers["x-test-header"] = "changed"
	agentCfg.Proxy.URL = "http://changed.example.com:8080"
	agentCfg.Proxy.Headers["Proxy-Authorization"] = "changed"
	agentCfg.Capabilities[AcceptsRemoteConfig] = false
	agentCfg.ComponentsAllowed["receivers"][0] = "prometheus"
	agentCfg.AgentDescription.NonIdentifyingAttributes["environment"] = "changed"

	assert.Equal(t, "header-value", cfg.Headers["x-test-header"])
	assert.Equal(t, "http://proxy.example.com:8080", cfg.Proxy.URL)
	assert.Equal(t, "proxy-token", cfg.Proxy.Headers["Proxy-Authorization"])
	assert.True(t, cfg.Capabilities[AcceptsRemoteConfig])
	assert.Equal(t, []string{"otlp"}, cfg.ComponentsAllowed["receivers"])
	assert.Equal(t, "test", cfg.AgentDescription.NonIdentifyingAttributes["environment"])
}

func TestNewStandaloneAgentConfigPreservesTLS(t *testing.T) {
	cfg := NewConfig(logr.Discard())
	cfg.TLS = &v1alpha1.OpAMPBridgeTLSConfig{InsecureSkipVerify: true}

	agentCfg := NewStandaloneAgentConfig(cfg, StandaloneAgentConfig{}, "test-cluster-id")

	require.Equal(t, cfg.TLS, agentCfg.TLS)
	assert.NotSame(t, cfg.TLS, agentCfg.TLS)
}

func TestNewStandaloneAgentConfigMergesAgentDescription(t *testing.T) {
	cfg := NewConfig(logr.Discard())
	cfg.Mode = standaloneMode
	cfg.AgentDescription.NonIdentifyingAttributes = map[string]string{
		"deployment.environment": "staging",
		"global":                 "default",
	}

	agentCfg := NewStandaloneAgentConfig(cfg, StandaloneAgentConfig{
		Namespace: "default",
		Type:      "otel-collector",
		Description: AgentDescription{
			NonIdentifyingAttributes: map[string]string{
				"deployment.environment": "production",
				"agent":                  "collector-a",
				"k8s.workload.name":      "user-supplied-workload-name",
			},
		},
		WorkloadRef: StandaloneWorkloadRef{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
			Name:       "collector-workload",
		},
	}, "test-cluster-id")

	desc := agentCfg.GetDescription()
	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: "deployment.environment", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: "production"},
	}})
	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: "global", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: "default"},
	}})
	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: "agent", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: "collector-a"},
	}})
	assert.Contains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: "k8s.workload.name", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: "collector-workload"},
	}})
	assert.NotContains(t, desc.NonIdentifyingAttributes, &protobufs.KeyValue{Key: "k8s.workload.name", Value: &protobufs.AnyValue{
		Value: &protobufs.AnyValue_StringValue{StringValue: "user-supplied-workload-name"},
	}})
}

func TestNewStandaloneAgentConfigGeneratesInstanceIDFromAgentIdentity(t *testing.T) {
	cfg := NewConfig(logr.Discard())
	agent := StandaloneAgentConfig{
		Namespace: "default",
		Type:      "otel-collector",
		WorkloadRef: StandaloneWorkloadRef{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
			Name:       "collector-workload",
		},
	}

	firstCluster := NewStandaloneAgentConfig(cfg, agent, "first-cluster")
	secondCluster := NewStandaloneAgentConfig(cfg, agent, "second-cluster")

	assert.Equal(t, uuid.NewSHA1(uuid.NameSpaceURL, []byte("first-cluster/default/Deployment/collector-workload/otel-collector")), firstCluster.GetInstanceId())
	assert.NotEqual(t, firstCluster.GetInstanceId(), secondCluster.GetInstanceId())
}

func TestValidateMessageAttestation(t *testing.T) {
	tests := []struct {
		name        string
		attestation *MessageAttestationConfig
		wantErr     string
	}{
		{name: "not set"},
		{name: "trust anchor file", attestation: &MessageAttestationConfig{TrustAnchorFile: "/etc/anchor/ca.crt"}},
		{name: "tofu", attestation: &MessageAttestationConfig{TOFU: &TOFUConfig{AnchorFile: "/var/lib/bridge/anchor.pem"}}},
		{
			name:        "neither",
			attestation: &MessageAttestationConfig{},
			wantErr:     "messageAttestation requires exactly one of trustAnchorFile or tofu",
		},
		{
			name: "both",
			attestation: &MessageAttestationConfig{
				TrustAnchorFile: "/etc/anchor/ca.crt",
				TOFU:            &TOFUConfig{AnchorFile: "/var/lib/bridge/anchor.pem"},
			},
			wantErr: "messageAttestation requires exactly one of trustAnchorFile or tofu",
		},
		{
			name:        "tofu without anchor file",
			attestation: &MessageAttestationConfig{TOFU: &TOFUConfig{}},
			wantErr:     "messageAttestation.tofu.anchorFile is required",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := NewConfig(logr.Discard())
			cfg.MessageAttestation = tt.attestation
			err := cfg.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

func TestValidateRejectsManagedCapabilities(t *testing.T) {
	for _, capability := range []Capability{RequiresPayloadTrustVerification, AcceptsPayloadTrustAnchorTOFU} {
		t.Run(string(capability), func(t *testing.T) {
			cfg := NewConfig(logr.Discard())
			cfg.Capabilities = map[Capability]bool{ReportsHealth: true, capability: true}
			err := cfg.Validate()
			assert.EqualError(t, err, fmt.Sprintf("capability %q cannot be enabled in capabilities; use messageAttestation instead", capability))
		})
	}
}

func TestValidateAcceptsDisabledManagedCapabilities(t *testing.T) {
	cfg := NewConfig(logr.Discard())
	cfg.Endpoint = "ws://127.0.0.1:4320/v1/opamp"
	cfg.Capabilities = map[Capability]bool{ReportsHealth: true, RequiresPayloadTrustVerification: false, AcceptsPayloadTrustAnchorTOFU: false}
	require.NoError(t, cfg.Validate())
	assert.Equal(t, protobufs.AgentCapabilities_AgentCapabilities_ReportsHealth, cfg.GetCapabilities())
}

func TestGetCapabilitiesMessageAttestation(t *testing.T) {
	requiresBit := protobufs.AgentCapabilities_AgentCapabilities_RequiresPayloadTrustVerification
	tofuBit := protobufs.AgentCapabilities_AgentCapabilities_AcceptsPayloadTrustAnchorTOFU

	cfg := NewConfig(logr.Discard())
	cfg.Capabilities = map[Capability]bool{ReportsHealth: true}
	assert.Zero(t, cfg.GetCapabilities()&requiresBit, "flag must be off without messageAttestation")

	cfg.MessageAttestation = &MessageAttestationConfig{TOFU: &TOFUConfig{AnchorFile: "/var/lib/bridge/anchor.pem"}}
	capabilities := cfg.GetCapabilities()
	assert.NotZero(t, capabilities&requiresBit)
	assert.Zero(t, capabilities&tofuBit, "opamp-go sets AcceptsPayloadTrustAnchorTOFU itself")

	cfg.Capabilities[AcceptsPayloadTrustAnchorTOFU] = true
	assert.Zero(t, cfg.GetCapabilities()&tofuBit, "managed capabilities are never taken from the list")
}

func TestGetPayloadTrustProvider(t *testing.T) {
	ca, _, err := signing.GenerateCA(signing.AlgorithmECDSAP256SHA256, signing.CertOptions{CommonName: "test-ca"})
	require.NoError(t, err)
	anchorFile := filepath.Join(t.TempDir(), "ca.crt")
	require.NoError(t, os.WriteFile(anchorFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}), 0o600))

	t.Run("not set", func(t *testing.T) {
		provider, err := NewConfig(logr.Discard()).GetPayloadTrustProvider()
		require.NoError(t, err)
		assert.Nil(t, provider)
	})
	t.Run("trust anchor file", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.MessageAttestation = &MessageAttestationConfig{TrustAnchorFile: anchorFile}
		provider, err := cfg.GetPayloadTrustProvider()
		require.NoError(t, err)
		require.NotNil(t, provider)
		_, isEnroller := provider.(signing.TOFUEnroller)
		assert.False(t, isEnroller)
	})
	t.Run("missing trust anchor file fails", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.MessageAttestation = &MessageAttestationConfig{TrustAnchorFile: filepath.Join(t.TempDir(), "missing.crt")}
		_, err := cfg.GetPayloadTrustProvider()
		assert.ErrorIs(t, err, signing.ErrLoadCAFile)
	})
	t.Run("tofu", func(t *testing.T) {
		cfg := NewConfig(logr.Discard())
		cfg.MessageAttestation = &MessageAttestationConfig{TOFU: &TOFUConfig{AnchorFile: filepath.Join(t.TempDir(), "anchor.pem")}}
		provider, err := cfg.GetPayloadTrustProvider()
		require.NoError(t, err)
		_, isEnroller := provider.(signing.TOFUEnroller)
		assert.True(t, isEnroller)
	})
}

func TestNewStandaloneAgentConfigCopiesMessageAttestation(t *testing.T) {
	base := NewConfig(logr.Discard())
	base.MessageAttestation = &MessageAttestationConfig{TOFU: &TOFUConfig{AnchorFile: "/var/lib/bridge/anchor.pem"}}
	agent := StandaloneAgentConfig{
		Namespace:   "default",
		Type:        "collector",
		WorkloadRef: StandaloneWorkloadRef{APIVersion: "apps/v1", Kind: "Deployment", Name: "first"},
	}

	cfg := NewStandaloneAgentConfig(base, agent, "cluster-id")

	require.NotNil(t, cfg.MessageAttestation)
	assert.Equal(t, base.MessageAttestation, cfg.MessageAttestation)
	cfg.MessageAttestation.TOFU.AnchorFile = "/changed"
	assert.Equal(t, "/var/lib/bridge/anchor.pem", base.MessageAttestation.TOFU.AnchorFile, "standalone config must not share the base pointer")
}

func TestLoadFromFileMessageAttestation(t *testing.T) {
	cfg := NewConfig(logr.Discard())
	require.NoError(t, LoadFromFile(cfg, "./testdata/agentwithmessageattestation.yaml"))
	require.NoError(t, cfg.Validate())
	assert.Equal(t, &MessageAttestationConfig{TrustAnchorFile: "/etc/opamp-bridge/trust-anchor/ca.crt"}, cfg.MessageAttestation)
}
