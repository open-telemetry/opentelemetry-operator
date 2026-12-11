# Manager configuration reference

The OpenTelemetry Operator manager accepts configuration through four mechanisms, applied in this order (later sources override earlier ones):

1. **Built-in defaults** (`internal/config.New()`)
2. **`--config-file`** — YAML file (see [examples](#yaml-config-file))
3. **Environment variables**
4. **Command-line flags**

The `operator` and `webhook-server` subcommands share this configuration model. Additional controller-runtime logging flags (`--zap-log-level`, `--zap-time-encoding`, and related `--zap-*` flags) are registered separately and are not part of the table below.

Operator-wide feature gates use `--feature-gates` / `FEATURE_GATES` and are documented separately from auto-instrumentation language gates in [feature-gates.md](feature-gates.md).

## YAML config file

Pass a file with `--config-file`:

```yaml
watch-namespace: observability
enable-leader-election: true
metrics-addr: ":8443"
tls:
  minversion: VersionTLS13
  configureoperands: true
zap:
  level-format: lowercase
```

Nested blocks use lowercase keys matching the struct tags in `internal/config/config.go`. See `internal/config/testdata/` for full examples including default instrumentation when CRDs are absent.

## Configuration reference

<!-- BEGIN GENERATED CONFIG -->

### General

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `ignore-missing-collector-crds` | `--ignore-missing-collector-crds` | `IGNORE_MISSING_COLLECTOR_CRDS` | `false` | Ignore missing OpenTelemetryCollector CRDs presence in the cluster |
| `enable-leader-election` | `--enable-leader-election` | `ENABLE_LEADER_ELECTION` | `false` | Enable leader election for controller manager. Enabling this will ensure there is only one active controller manager. |
| `webhook-port` | `--webhook-port` | `WEBHOOK_PORT` | `9443` | The port the webhook endpoint binds to. |
| `watch-namespace` | `--watch-namespace` | `WATCH_NAMESPACE` | — | Comma-separated list of namespaces the operator should watch for CustomResources. Empty means watch all namespaces. |
| `enable-webhooks` | `--enable-webhooks` | `ENABLE_WEBHOOKS` | `true` | Enable webhooks for the controllers |
| `openshift-webhook-replicas` | `--openshift-webhook-replicas` | `OPENSHIFT_WEBHOOK_REPLICAS` | `2` | Number of replicas for the standalone pod webhook deployment on OpenShift. Set 0 to disable. |

### Metrics, health, and profiling

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `metrics-addr` | `--metrics-addr` | `METRICS_ADDR` | `:8443` | The address the metric endpoint binds to. |
| `metrics-secure` | `--metrics-secure` | `METRICS_SECURE` | `true` | Enable secure serving for metrics endpoint with authentication and authorization. When enabled ano no TLS certificates are provided, the operator generates self signed certificates. |
| `metrics-tls-cert-file` | `--metrics-tls-cert-file` | `METRICS_TLS_CERT_FILE` | — | TLS certificate file for the metrics server |
| `metrics-tls-key-file` | `--metrics-tls-key-file` | `METRICS_TLS_KEY_FILE` | — | TLS private key file for the metrics server |
| `health-probe-addr` | `--health-probe-addr` | `HEALTH_PROBE_ADDR` | `:8081` | The address the probe endpoint binds to. |
| `pprof-addr` | `--pprof-addr` | `PPROF_ADDR` | — | The address to expose the pprof server. Default is empty string which disables the pprof server. |
| `enable-cr-metrics` | `--enable-cr-metrics` | `ENABLE_CR_METRICS` | `false` | Controls whether exposing the CR metrics is enabled |
| `create-service-monitor-operator-metrics` | `--create-sm-operator-metrics` | `CREATE_SM_OPERATOR_METRICS` | `false` | Create a ServiceMonitor for the operator metrics |

### TLS

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `tls.useclusterprofile` | `--tls-cluster-profile` | `TLS_CLUSTER_PROFILE` | `false` | Retrieves the TLS profile (min version and ciphers) from the cluster. Supported only on OpenShift clusters. The TLS profile is obtained from APIServer CR. |
| `tls.configureoperands` | `--tls-configure-operands` | `TLS_CONFIGURE_OPERANDS` | `false` | Configures TLS version and cyphers in operands. |
| `tls.minversion` | `--tls-min-version` | `TLS_MIN_VERSION` | `VersionTLS12` | Minimum TLS version supported. Value must match version names from https://golang.org/pkg/crypto/tls/#pkg-constants. |
| `tls.ciphersuites` | `--tls-cipher-suites` | `TLS_CIPHER_SUITES` | — | Comma-separated list of cipher suites for the server. Values are from tls package constants (https://golang.org/pkg/crypto/tls/#pkg-constants). If omitted, the default Go cipher suites will be used |
| `tls.curvepreferences` | `--tls-curve-preferences` | `TLS_CURVE_PREFERENCES` | — | Comma-separated list of numeric Go crypto/tls CurveID values for TLS. See https://pkg.go.dev/crypto/tls#CurveID for supported values. If omitted, the default Go curves will be used |

### Logging encoder

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `zap.message-key` | `--zap-message-key` | `ZAP_MESSAGE_KEY` | `message` | The message key to be used in the customized Log Encoder |
| `zap.time-key` | `--zap-time-key` | `ZAP_TIME_KEY` | `timestamp` | The time key to be used in the customized Log Encoder |
| `zap.level-key` | `--zap-level-key` | `ZAP_LEVEL_KEY` | `level` | The level key to be used in the customized Log Encoder |
| `zap.level-format` | `--zap-level-format` | `ZAP_LEVEL_FORMAT` | `uppercase` | The level format to be used in the customized Log Encoder |

### Filters

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `labels-filter` | `--labels-filter` | `LABELS_FILTER` | — | Labels to filter away from propagating onto deploys. It should be a string array containing patterns, which are literal strings optionally containing a * wildcard character. Example: --labels-filter=.*filter.out will filter out labels that looks like: label.filter.out: true |
| `annotations-filter` | `--annotations-filter` | `ANNOTATIONS_FILTER` | `^kubectl\.kubernetes\.io/last-applied-configuration$` | Annotations to filter away from propagating onto deploys. It should be a string array containing patterns, which are literal strings optionally containing a * wildcard character. Example: --annotations-filter=.*filter.out will filter out annotations that looks like: annotation.filter.out: true |

### Component images

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `targetallocator-image` | `--target-allocator-image` | `RELATED_IMAGE_TARGET_ALLOCATOR` | `ghcr.io/open-telemetry/opentelemetry-operator/target-allocator:0.0.0` | The default OpenTelemetry target allocator image. This image is used when no image is specified in the CustomResource. |
| `operatoropampbridge-image` | `--operator-opamp-bridge-image` | `RELATED_IMAGE_OPERATOR_OPAMP_BRIDGE` | `ghcr.io/open-telemetry/opentelemetry-operator/operator-opamp-bridge:0.0.0` | The default OpenTelemetry Operator OpAMP Bridge image. This image is used when no image is specified in the CustomResource. |
| `auto-instrumentation-ruby-image` | `--auto-instrumentation-ruby-image` | `RELATED_IMAGE_AUTO_INSTRUMENTATION_RUBY` | `ghcr.io/open-telemetry/opentelemetry-ruby-instrumentation/autoinstrumentation-ruby:0.0.0` | The default OpenTelemetry Ruby instrumentation image. This image is used when no image is specified in the CustomResource. |
| `auto-instrumentation-python-image` | `--auto-instrumentation-python-image` | `RELATED_IMAGE_AUTO_INSTRUMENTATION_PYTHON` | `ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-python:0.0.0` | The default OpenTelemetry Python instrumentation image. This image is used when no image is specified in the CustomResource. |
| `collector-image` | `--collector-image` | `RELATED_IMAGE_COLLECTOR` | `ghcr.io/open-telemetry/opentelemetry-collector-releases/opentelemetry-collector:0.0.0` | The default OpenTelemetry collector image. This image is used when no image is specified in the CustomResource. |
| `clusterobservability-collector-image` | `--clusterobservability-collector-image` | `RELATED_IMAGE_CLUSTER_OBSERVABILITY_COLLECTOR` | `ghcr.io/open-telemetry/opentelemetry-collector-releases/opentelemetry-collector-k8s:0.0.0` | The OpenTelemetry collector image used for collectors generated by the ClusterObservability reconciler. Defaults to the k8s distribution. |
| `auto-instrumentation-php-image` | `--auto-instrumentation-php-image` | `RELATED_IMAGE_AUTO_INSTRUMENTATION_PHP` | `ghcr.io/opentelemetry-php/autoinstrumentation-php:0.0.0` | The default OpenTelemetry php instrumentation image. This image is used when no image is specified in the CustomResource. |
| `auto-instrumentation-dot-net-image` | `--auto-instrumentation-dotnet-image` | `RELATED_IMAGE_AUTO_INSTRUMENTATION_DOTNET` | `ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-dotnet:0.0.0` | The default OpenTelemetry DotNet instrumentation image. This image is used when no image is specified in the CustomResource. |
| `auto-instrumentation-go-image` | `--auto-instrumentation-go-image` | `RELATED_IMAGE_AUTO_INSTRUMENTATION_GO` | `ghcr.io/open-telemetry/opentelemetry-go-instrumentation/autoinstrumentation-go:0.0.0` | The default OpenTelemetry Go instrumentation image. This image is used when no image is specified in the CustomResource. |
| `auto-instrumentation-apache-httpd-image` | `--auto-instrumentation-apache-httpd-image` | `RELATED_IMAGE_AUTO_INSTRUMENTATION_APACHE_HTTPD` | `ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-apache-httpd:0.0.0` | The default OpenTelemetry Apache HTTPD instrumentation image. This image is used when no image is specified in the CustomResource. |
| `auto-instrumentation-nginx-image` | `--auto-instrumentation-nginx-image` | `RELATED_IMAGE_AUTO_INSTRUMENTATION_NGINX` | `ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-apache-httpd:0.0.0` | The default OpenTelemetry Nginx instrumentation image. This image is used when no image is specified in the CustomResource. |
| `auto-instrumentation-node-js-image` | `--auto-instrumentation-nodejs-image` | `RELATED_IMAGE_AUTO_INSTRUMENTATION_NODEJS` | `ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-nodejs:0.0.0` | The default OpenTelemetry NodeJS instrumentation image. This image is used when no image is specified in the CustomResource. |
| `auto-instrumentation-java-image` | `--auto-instrumentation-java-image` | `RELATED_IMAGE_AUTO_INSTRUMENTATION_JAVA` | `ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-java:0.0.0` | The default OpenTelemetry Java instrumentation image. This image is used when no image is specified in the CustomResource. |

### Auto-instrumentation toggles

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `enable-multi-instrumentation` | `--enable-multi-instrumentation` | `ENABLE_MULTI_INSTRUMENTATION` | `true` | Controls whether the operator supports multi instrumentation |
| `enable-apache-httpd-instrumentation` | `--enable-apache-httpd-instrumentation` | `ENABLE_APACHE_HTTPD_AUTO_INSTRUMENTATION` | `true` | Controls whether the operator supports Apache HTTPD auto-instrumentation |
| `enable-php-auto-instrumentation` | `--enable-php-instrumentation` | `ENABLE_PHP_AUTO_INSTRUMENTATION` | `false` | Controls whether the operator supports php auto-instrumentation |
| `enable-dot-net-auto-instrumentation` | `--enable-dotnet-instrumentation` | `ENABLE_DOTNET_AUTO_INSTRUMENTATION` | `true` | Controls whether the operator supports dotnet auto-instrumentation |
| `enable-go-auto-instrumentation` | `--enable-go-instrumentation` | `ENABLE_GO_AUTO_INSTRUMENTATION` | `false` | Controls whether the operator supports Go auto-instrumentation |
| `enable-nginx-auto-instrumentation` | `--enable-nginx-instrumentation` | `ENABLE_NGINX_AUTO_INSTRUMENTATION` | `false` | Controls whether the operator supports nginx auto-instrumentation |
| `enable-ruby-auto-instrumentation` | `--enable-ruby-instrumentation` | `ENABLE_RUBY_AUTO_INSTRUMENTATION` | `false` | Controls whether the operator supports ruby auto-instrumentation |
| `enable-python-auto-instrumentation` | `--enable-python-instrumentation` | `ENABLE_PYTHON_AUTO_INSTRUMENTATION` | `true` | Controls whether the operator supports python auto-instrumentation |
| `enable-node-js-auto-instrumentation` | `--enable-nodejs-instrumentation` | `ENABLE_NODEJS_AUTO_INSTRUMENTATION` | `true` | Controls whether the operator supports nodejs auto-instrumentation |
| `enable-java-auto-instrumentation` | `--enable-java-instrumentation` | `ENABLE_JAVA_AUTO_INSTRUMENTATION` | `true` | Controls whether the operator supports java auto-instrumentation |

### OpenShift and FIPS

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `openshift-create-dashboard` | `--openshift-create-dashboard` | `OPENSHIFT_CREATE_DASHBOARD` | `false` | Create an OpenShift dashboard for monitoring the OpenTelemetryCollector instances |
| `fips-disabled-components` | `--fips-disabled-components` | `FIPS_DISABLED_COMPONENTS` | `uppercase` | Disabled collector components when operator runs on FIPS enabled platform. Example flag value =receiver.foo,receiver.bar,exporter.baz |

### Feature gates

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `feature-gates` | `--feature-gates` | `FEATURE_GATES` | — | Comma-separated list of feature gates to enable/disable. Format: gate1,gate2,-gate3 where the - prefix disables the gate. The --feature-gates CLI flag is registered separately in cmd/operator. |

### File-only keys

| YAML key | CLI flag | Environment variable | Default | Description |
|----------|----------|----------------------|---------|-------------|
| `collector-configmap-entry` | — | — | `collector.yaml` | ConfigMap key for the collector configuration. |
| `target-allocator-configmap-entry` | — | — | `targetallocator.yaml` | ConfigMap key for the Target Allocator configuration. |
| `operator-op-amp-bridge-configmap-entry` | — | — | `remoteconfiguration.yaml` | ConfigMap key for the OpAMP bridge configuration. |
| `enable-instrumentation-crds` | — | — | `true` | When false, use the embedded default instrumentation instead of looking for Instrumentation CRDs. |

<!-- END GENERATED CONFIG -->
## Source of truth

Configuration structs and defaults: [`internal/config/config.go`](https://github.com/open-telemetry/opentelemetry-operator/blob/main/internal/config/config.go).
