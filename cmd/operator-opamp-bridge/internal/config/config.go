// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"github.com/google/uuid"
	opampclient "github.com/open-telemetry/opamp-go/client"
	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/klog/v2"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	"github.com/open-telemetry/opentelemetry-operator/apis/v1alpha1"
	"github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/open-telemetry/opentelemetry-operator/cmd/operator-opamp-bridge/internal/logger"
	"github.com/open-telemetry/opentelemetry-operator/internal/version"
)

const (
	agentType          = "io.opentelemetry.operator-opamp-bridge"
	bridgeAttributeKey = "opentelemetry.io/opamp.bridge.mode"
	operatorMode       = "operator"
	standaloneMode     = "standalone"
)

var (
	hostname, _   = os.Hostname()
	schemeBuilder = k8sruntime.NewSchemeBuilder(registerKnownTypes)
)

func registerKnownTypes(s *k8sruntime.Scheme) error {
	s.AddKnownTypes(v1alpha1.GroupVersion, &v1alpha1.OpenTelemetryCollector{}, &v1alpha1.OpenTelemetryCollectorList{})
	s.AddKnownTypes(v1beta1.GroupVersion, &v1beta1.OpenTelemetryCollector{}, &v1beta1.OpenTelemetryCollectorList{})
	metav1.AddToGroupVersion(s, v1alpha1.GroupVersion)
	metav1.AddToGroupVersion(s, v1beta1.GroupVersion)
	return nil
}

func GetLogger() logr.Logger {
	return zap.New(zap.UseFlagOptions(&zapCmdLineOpts))
}

type Capability string

const (
	Unspecified                    Capability = "Unspecified"
	ReportsStatus                  Capability = "ReportsStatus"
	AcceptsRemoteConfig            Capability = "AcceptsRemoteConfig"
	ReportsEffectiveConfig         Capability = "ReportsEffectiveConfig"
	AcceptsPackages                Capability = "AcceptsPackages"
	ReportsPackageStatuses         Capability = "ReportsPackageStatuses"
	ReportsOwnTraces               Capability = "ReportsOwnTraces"
	ReportsOwnMetrics              Capability = "ReportsOwnMetrics"
	ReportsOwnLogs                 Capability = "ReportsOwnLogs"
	AcceptsOpAMPConnectionSettings Capability = "AcceptsOpAMPConnectionSettings"
	AcceptsOtherConnectionSettings Capability = "AcceptsOtherConnectionSettings"
	AcceptsRestartCommand          Capability = "AcceptsRestartCommand"
	ReportsHealth                  Capability = "ReportsHealth"
	ReportsRemoteConfig            Capability = "ReportsRemoteConfig"
)

type Config struct {
	// KubeConfigFilePath is empty if InClusterConfig() should be used, otherwise it's a path to where a valid
	// kubernetes configuration file.
	KubeConfigFilePath string       `yaml:"kubeConfigFilePath,omitempty"`
	ListenAddr         string       `yaml:"listenAddr,omitempty"`
	HealthListenAddr   string       `yaml:"healthListenAddr,omitempty"`
	ClusterConfig      *rest.Config `yaml:"-"`
	RootLogger         logr.Logger  `yaml:"-"`
	instanceId         uuid.UUID    `yaml:"-"`

	// ComponentsAllowed is a list of allowed OpenTelemetry components for each pipeline type (receiver, processor, etc.)
	ComponentsAllowed map[string][]string            `yaml:"componentsAllowed,omitempty"`
	Endpoint          string                         `yaml:"endpoint"`
	TLS               *v1alpha1.OpAMPBridgeTLSConfig `yaml:"tls,omitempty"`
	Headers           Headers                        `yaml:"headers,omitempty"`
	OAuth2            *OAuth2Config                  `yaml:"oauth2,omitempty"`
	Proxy             *ProxyConfig                   `yaml:"proxy,omitempty"`
	Capabilities      map[Capability]bool            `yaml:"capabilities"`
	HeartbeatInterval time.Duration                  `yaml:"heartbeatInterval,omitempty"`
	Name              string                         `yaml:"name,omitempty"`
	AgentDescription  AgentDescription               `yaml:"description,omitempty"`
	Standalone        StandaloneConfig               `yaml:"standalone,omitempty"`

	// Mode selects the operating mode: "operator" (default) uses OpenTelemetryCollector CRDs,
	// "standalone" manages static Kubernetes config sources from this config.
	Mode string `yaml:"mode,omitempty"`
}

// AgentDescription is copied from the OpAMP Extension in the collector.
// https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/ccc3e6ed6386d404eb4beddd257ff979d2a346f4/extension/opampextension/config.go#L48
type AgentDescription struct {
	// NonIdentifyingAttributes are a map of key-value pairs that may be specified to provide
	// extra information about the agent to the OpAMP server.
	NonIdentifyingAttributes map[string]string `yaml:"non_identifying_attributes"`
}

type OAuth2Config struct {
	ClientID         string            `yaml:"clientId,omitempty"`
	ClientIDFile     string            `yaml:"clientIdFile,omitempty"`
	ClientSecretFile string            `yaml:"clientSecretFile"`
	TokenURL         string            `yaml:"tokenUrl"`
	Scopes           []string          `yaml:"scopes,omitempty"`
	EndpointParams   map[string]string `yaml:"endpointParams,omitempty"`
	Timeout          time.Duration     `yaml:"timeout,omitempty"`
	ExpiryBuffer     time.Duration     `yaml:"expiryBuffer,omitempty"`
}

type ProxyConfig struct {
	URL     string  `yaml:"url,omitempty"`
	Headers Headers `yaml:"headers,omitempty"`
}

type StandaloneConfig struct {
	Agents []StandaloneAgentConfig `yaml:"agents,omitempty"`
}

type StandaloneAgentConfig struct {
	Namespace   string                           `yaml:"namespace"`
	Type        string                           `yaml:"type"`
	WorkloadRef StandaloneWorkloadRef            `yaml:"workloadRef"`
	Config      map[string]StandaloneConfigEntry `yaml:"config"`
	Description AgentDescription                 `yaml:"description,omitempty"`
}

type StandaloneWorkloadRef struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Name       string `yaml:"name"`
}

type StandaloneConfigEntryKind string

const (
	StandaloneConfigEntryKindConfigMap StandaloneConfigEntryKind = "configmap"
)

func (k StandaloneConfigEntryKind) IsValid() bool {
	// use switch case as we add more supported values
	return k == StandaloneConfigEntryKindConfigMap
}

type StandaloneConfigEntry struct {
	Kind StandaloneConfigEntryKind `yaml:"kind"`
	Name string                    `yaml:"name"`
	Key  string                    `yaml:"key"`
}

func NewConfig(logger logr.Logger) *Config {
	return &Config{
		instanceId:         mustGetInstanceId(),
		Name:               opampBridgeName,
		ListenAddr:         defaultServerListenAddr,
		HealthListenAddr:   defaultHealthListenAddr,
		HeartbeatInterval:  defaultHeartbeatInterval,
		KubeConfigFilePath: defaultKubeConfigPath,
		Mode:               defaultMode,
		RootLogger:         logger,
	}
}

func (c *Config) CreateClient() opampclient.OpAMPClient {
	opampLogger := logger.NewLogger(c.RootLogger.WithName("client"))
	agentScheme := c.GetAgentScheme()
	if agentScheme == "http" || agentScheme == "https" {
		return opampclient.NewHTTP(opampLogger)
	}
	return opampclient.NewWebSocket(opampLogger)
}

func (c *Config) GetComponentsAllowed() map[string]map[string]bool {
	m := make(map[string]map[string]bool)
	for component, componentSet := range c.ComponentsAllowed {
		if _, ok := m[component]; !ok {
			m[component] = make(map[string]bool)
		}
		for _, s := range componentSet {
			m[component][s] = true
		}
	}
	return m
}

func (c *Config) GetCapabilities() protobufs.AgentCapabilities {
	var capabilities int32
	for capability, enabled := range c.Capabilities {
		if !enabled {
			continue
		}
		// This is a helper so that we don't force consumers to prefix every agent capability
		formatted := fmt.Sprintf("AgentCapabilities_%s", capability)
		if v, ok := protobufs.AgentCapabilities_value[formatted]; ok {
			capabilities = v | capabilities
		}
	}
	return protobufs.AgentCapabilities(capabilities)
}

func (c *Config) GetAgentScheme() string {
	uri, err := url.ParseRequestURI(c.Endpoint)
	if err != nil {
		return ""
	}
	return uri.Scheme
}

func (c *Config) GetAgentType() string {
	if c.Name != opampBridgeName && c.Mode == standaloneMode {
		return c.Name
	}
	return agentType
}

func (*Config) GetAgentVersion() string {
	return version.OperatorOpAMPBridge()
}

func (c *Config) GetInstanceId() uuid.UUID {
	return c.instanceId
}

func (c *Config) GetDescription() *protobufs.AgentDescription {
	return &protobufs.AgentDescription{
		IdentifyingAttributes: []*protobufs.KeyValue{
			keyValuePair("service.name", c.GetAgentType()),
			keyValuePair("service.instance.id", c.GetInstanceId().String()),
			keyValuePair("service.version", c.GetAgentVersion()),
		},
		NonIdentifyingAttributes: c.AgentDescription.nonIdentifyingAttributes(map[string]string{
			"os.family": runtime.GOOS,
			"host.name": hostname,
		}, map[string]string{
			bridgeAttributeKey: c.Mode,
		}),
	}
}

func NewStandaloneAgentConfig(base *Config, agent StandaloneAgentConfig, clusterID string) *Config {
	nonIdentifyingAttributes := map[string]string{}
	maps.Copy(nonIdentifyingAttributes, base.AgentDescription.NonIdentifyingAttributes)
	maps.Copy(nonIdentifyingAttributes, agent.Description.NonIdentifyingAttributes)
	nonIdentifyingAttributes["k8s.cluster.uid"] = clusterID
	nonIdentifyingAttributes["k8s.namespace.name"] = agent.Namespace
	nonIdentifyingAttributes["k8s.workload.name"] = agent.WorkloadRef.Name
	nonIdentifyingAttributes["k8s.workload.type"] = agent.WorkloadRef.Kind
	nonIdentifyingAttributes["opentelemetry.io/agent.type"] = agent.Type
	nonIdentifyingAttributes["host.name"] = agent.WorkloadRef.Name

	headers := Headers{}
	maps.Copy(headers, base.Headers)

	capabilities := map[Capability]bool{}
	maps.Copy(capabilities, base.Capabilities)

	return &Config{
		KubeConfigFilePath: base.KubeConfigFilePath,
		ListenAddr:         base.ListenAddr,
		HealthListenAddr:   base.HealthListenAddr,
		ClusterConfig:      base.ClusterConfig,
		RootLogger:         base.RootLogger,
		instanceId:         uuid.NewSHA1(uuid.NameSpaceURL, fmt.Appendf(nil, "%s/%s/%s/%s/%s", clusterID, agent.Namespace, agent.WorkloadRef.Kind, agent.WorkloadRef.Name, agent.Type)),
		ComponentsAllowed:  cloneStringSliceMap(base.ComponentsAllowed),
		Endpoint:           base.Endpoint,
		TLS:                base.TLS.DeepCopy(),
		OAuth2:             cloneOAuth2Config(base.OAuth2),
		Proxy:              cloneProxyConfig(base.Proxy),
		Headers:            headers,
		Capabilities:       capabilities,
		HeartbeatInterval:  base.HeartbeatInterval,
		Name:               agent.WorkloadRef.Name,
		AgentDescription: AgentDescription{
			NonIdentifyingAttributes: nonIdentifyingAttributes,
		},
		Mode: standaloneMode,
	}
}

func cloneOAuth2Config(in *OAuth2Config) *OAuth2Config {
	if in == nil {
		return nil
	}
	out := *in
	out.Scopes = slices.Clone(in.Scopes)
	out.EndpointParams = maps.Clone(in.EndpointParams)
	return &out
}

func cloneProxyConfig(in *ProxyConfig) *ProxyConfig {
	if in == nil {
		return nil
	}
	out := &ProxyConfig{
		URL: in.URL,
	}
	if in.Headers != nil {
		out.Headers = Headers{}
		maps.Copy(out.Headers, in.Headers)
	}
	return out
}

func cloneStringSliceMap(in map[string][]string) map[string][]string {
	if in == nil {
		return nil
	}
	out := make(map[string][]string, len(in))
	for key, values := range in {
		out[key] = append([]string(nil), values...)
	}
	return out
}

func (c *Config) Validate() error {
	// Normalize empty mode (e.g. when Config is constructed directly without
	// NewConfig, or when mode is set to an explicit empty string) to the
	// documented default. This keeps logs/state consistent with the flag default.
	if c.Mode == "" {
		c.Mode = defaultMode
	}
	if err := c.validateOAuth2Config(); err != nil {
		return err
	}
	if err := c.validateProxyConfig(); err != nil {
		return err
	}
	switch c.Mode {
	case operatorMode, standaloneMode:
	default:
		return fmt.Errorf("invalid mode %q: must be %q or %q", c.Mode, operatorMode, standaloneMode)
	}
	if !c.IsStandaloneMode() {
		return nil
	}
	if len(c.Standalone.Agents) == 0 {
		return errors.New("standalone mode requires at least one configured agent")
	}
	agents := map[string]struct{}{}
	for _, agent := range c.Standalone.Agents {
		if strings.TrimSpace(agent.WorkloadRef.APIVersion) == "" {
			return errors.New("standalone agent workloadRef.apiVersion is required")
		}
		if !strings.EqualFold(agent.WorkloadRef.APIVersion, "apps/v1") {
			return fmt.Errorf("standalone agent workloadRef.apiVersion %q is unsupported", agent.WorkloadRef.APIVersion)
		}
		if strings.TrimSpace(agent.WorkloadRef.Kind) == "" {
			return errors.New("standalone agent workloadRef.kind is required")
		}
		if strings.TrimSpace(agent.WorkloadRef.Name) == "" {
			return errors.New("standalone agent workloadRef.name is required")
		}
		if strings.TrimSpace(agent.Namespace) == "" {
			return fmt.Errorf("standalone agent %q namespace is required", agent.WorkloadRef.Name)
		}
		if strings.TrimSpace(agent.Type) == "" {
			return fmt.Errorf("standalone agent %q type is required", agent.WorkloadRef.Name)
		}
		if !supportedStandaloneWorkloadKind(agent.WorkloadRef.Kind) {
			return fmt.Errorf("standalone agent %q has unsupported workloadRef.kind %q", agent.WorkloadRef.Name, agent.WorkloadRef.Kind)
		}
		agentKey := fmt.Sprintf("%s/%s/%s", agent.Namespace, strings.ToLower(agent.WorkloadRef.Kind), agent.WorkloadRef.Name)
		if _, ok := agents[agentKey]; ok {
			return fmt.Errorf("duplicate standalone agent workload %q", agentKey)
		}
		agents[agentKey] = struct{}{}
		if len(agent.Config) == 0 {
			return fmt.Errorf("standalone agent %q requires at least one config entry", agent.WorkloadRef.Name)
		}
		for remoteName, entry := range agent.Config {
			if strings.TrimSpace(remoteName) == "" {
				return fmt.Errorf("standalone agent %q config remote name is required", agent.WorkloadRef.Name)
			}
			if !entry.Kind.IsValid() {
				return fmt.Errorf("standalone agent %q config %q has unsupported kind %q", agent.WorkloadRef.Name, remoteName, entry.Kind)
			}
			if strings.TrimSpace(entry.Name) == "" {
				return fmt.Errorf("standalone agent %q config %q name is required", agent.WorkloadRef.Name, remoteName)
			}
			if strings.TrimSpace(entry.Key) == "" {
				return fmt.Errorf("standalone agent %q config %q key is required", agent.WorkloadRef.Name, remoteName)
			}
		}
	}
	return nil
}

func (c *Config) validateOAuth2Config() error {
	if c.OAuth2 == nil {
		return nil
	}
	hasClientID, hasClientIDFile := strings.TrimSpace(c.OAuth2.ClientID) != "", strings.TrimSpace(c.OAuth2.ClientIDFile) != ""
	if hasClientID == hasClientIDFile {
		return errors.New("exactly one of oauth2.clientId and oauth2.clientIdFile is required")
	}
	if strings.TrimSpace(c.OAuth2.ClientSecretFile) == "" {
		return errors.New("oauth2.clientSecretFile is required")
	}
	tokenURL, err := url.Parse(c.OAuth2.TokenURL)
	if err != nil || tokenURL.Scheme == "" || tokenURL.Host == "" {
		return fmt.Errorf("invalid oauth2.tokenUrl %q: must be an absolute URL", c.OAuth2.TokenURL)
	}
	if c.OAuth2.Timeout < 0 {
		return errors.New("oauth2.timeout must not be negative")
	}
	if c.OAuth2.ExpiryBuffer < 0 {
		return errors.New("oauth2.expiryBuffer must not be negative")
	}
	for key := range c.Headers {
		if http.CanonicalHeaderKey(key) == "Authorization" {
			return errors.New("headers.Authorization cannot be used with oauth2")
		}
	}
	return nil
}

func (c *Config) validateProxyConfig() error {
	if c.Proxy == nil {
		return nil
	}
	if strings.TrimSpace(c.Proxy.URL) == "" {
		if len(c.Proxy.Headers) > 0 {
			return errors.New("proxy.headers requires proxy.url")
		}
		return nil
	}
	proxyURL, err := parseProxyURL(c.Proxy.URL)
	if err != nil {
		return fmt.Errorf("invalid proxy.url %q: %w", c.Proxy.URL, err)
	}
	switch strings.ToLower(proxyURL.Scheme) {
	case "socks5", "socks5h":
		if len(c.Proxy.Headers) > 0 {
			return fmt.Errorf("proxy.headers cannot be used with %q proxy URLs; use URL userinfo for SOCKS username/password authentication", proxyURL.Scheme)
		}
	}
	return nil
}

func parseProxyURL(rawURL string) (*url.URL, error) {
	proxyURL, err := url.Parse(rawURL)
	if err != nil || proxyURL.Scheme == "" || proxyURL.Host == "" {
		proxyURL, err = url.Parse("http://" + rawURL)
		if err != nil {
			return nil, err
		}
	}
	if proxyURL.Hostname() == "" {
		return nil, url.InvalidHostError(rawURL)
	}
	return proxyURL, nil
}

func supportedStandaloneWorkloadKind(workloadKind string) bool {
	switch strings.ToLower(workloadKind) {
	case "deployment", "daemonset", "statefulset":
		return true
	default:
		return false
	}
}

// nonIdentifyingAttributes overlays configured non-identifying attributes on top of defaults for OpAMP reporting.
func (ad *AgentDescription) nonIdentifyingAttributes(defaults, forced map[string]string) []*protobufs.KeyValue {
	attrs := map[string]string{}
	maps.Copy(attrs, defaults)
	maps.Copy(attrs, ad.NonIdentifyingAttributes)
	maps.Copy(attrs, forced)

	toReturn := make([]*protobufs.KeyValue, len(attrs))
	i := 0
	for k, v := range attrs {
		toReturn[i] = keyValuePair(k, v)
		i++
	}
	return toReturn
}

func keyValuePair(key, value string) *protobufs.KeyValue {
	return &protobufs.KeyValue{
		Key: key,
		Value: &protobufs.AnyValue{
			Value: &protobufs.AnyValue_StringValue{
				StringValue: value,
			},
		},
	}
}

func mustGetInstanceId() uuid.UUID {
	u, err := uuid.NewV7()
	if err != nil {
		// This really should never happen and if it does, we should fail.
		panic(err)
	}
	return u
}

func (c *Config) GetNewInstanceId() uuid.UUID {
	c.instanceId = mustGetInstanceId()
	return c.instanceId
}

func (c *Config) RemoteConfigEnabled() bool {
	capabilities := c.GetCapabilities()
	return capabilities&protobufs.AgentCapabilities_AgentCapabilities_AcceptsRemoteConfig != 0
}

func (c *Config) RestartCommandEnabled() bool {
	capabilities := c.GetCapabilities()
	return capabilities&protobufs.AgentCapabilities_AgentCapabilities_AcceptsRestartCommand != 0
}

func (c *Config) GetKubernetesClient() (client.Client, error) {
	if c.Mode != standaloneMode {
		err := schemeBuilder.AddToScheme(scheme.Scheme)
		if err != nil {
			return nil, err
		}
	}
	return client.New(c.ClusterConfig, client.Options{
		Scheme: scheme.Scheme,
	})
}

func (c *Config) IsStandaloneMode() bool {
	return c.Mode == standaloneMode
}

func (c *Config) GetRestConfig() *rest.Config {
	return c.ClusterConfig
}

func Load(logger logr.Logger, args []string) (*Config, error) {
	flagSet := GetFlagSet(pflag.ExitOnError)
	err := flagSet.Parse(args)
	if err != nil {
		return nil, err
	}
	cfg := NewConfig(logger)
	configFilePath := defaultConfigFilePath
	// load the config from the config file
	configFilePathByFlag, changed, err := getConfigFilePath(flagSet)
	if err != nil {
		return nil, err
	}
	if changed {
		configFilePath = configFilePathByFlag
	}
	err = LoadFromFile(cfg, configFilePath)
	if err != nil {
		return nil, err
	}

	err = LoadFromCLI(cfg, flagSet)
	if err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func LoadFromCLI(target *Config, flagSet *pflag.FlagSet) error {
	klog.SetLogger(target.RootLogger)
	ctrl.SetLogger(target.RootLogger)

	if kubeConfigFilePath, changed, err := getKubeConfigFilePath(flagSet); err != nil {
		return err
	} else if changed {
		target.KubeConfigFilePath = kubeConfigFilePath
	}
	clusterConfig, errBuildFromConfig := clientcmd.BuildConfigFromFlags("", target.KubeConfigFilePath)
	if errBuildFromConfig != nil {
		pathError := &fs.PathError{}
		if ok := errors.As(errBuildFromConfig, &pathError); !ok {
			return errBuildFromConfig
		}
		clusterConfig, errBuildFromConfig = rest.InClusterConfig()
		if errBuildFromConfig != nil {
			return errBuildFromConfig
		}
	}
	target.ClusterConfig = clusterConfig

	if listenAddr, changed, err := getListenAddr(flagSet); err != nil {
		return err
	} else if changed {
		target.ListenAddr = listenAddr
	}
	if healthListenAddr, changed, err := getHealthListenAddr(flagSet); err != nil {
		return err
	} else if changed {
		target.HealthListenAddr = healthListenAddr
	}
	if heartbeatInterval, changed, err := getHeartbeatInterval(flagSet); err != nil {
		return err
	} else if changed {
		target.HeartbeatInterval = heartbeatInterval
	}
	if name, changed, err := getName(flagSet); err != nil {
		return err
	} else if changed {
		target.Name = name
	}
	if mode, changed, err := getMode(flagSet); err != nil {
		return err
	} else if changed {
		target.Mode = mode
	}
	return nil
}

func LoadFromFile(cfg *Config, configFile string) error {
	yamlFile, readErr := os.ReadFile(configFile)
	if readErr != nil {
		return readErr
	}
	envExpandedYaml := []byte(os.ExpandEnv(string(yamlFile)))
	if err := yaml.Unmarshal(envExpandedYaml, cfg); err != nil {
		return fmt.Errorf("error unmarshaling YAML: %w", err)
	}
	return nil
}
