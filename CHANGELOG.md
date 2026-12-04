# Changes by Version

<!-- next version -->

## 0.165.0

### 🧰 Bug fixes 🧰

- `collector`: Fix a data race in the multi-protocol receiver port parser that could give a Service the wrong port names when collectors are processed concurrently. (#5989)
  The parsers for receivers such as otlp, jaeger and loki wrote the port name into a default shared by every caller. They now work on a copy.
  
- `auto-instrumentation`: Keep volume mounts that only contain the Nginx or Apache Httpd config path as a substring when injecting the agent. (#2846)
  Only the config directory itself and mounts below it are now moved to the clone init container.
  A mount such as `/opt/app-root/etc/nginx/conf.d` stays on the application container.
  
- `opamp`: Preserve TLS settings for connections made by the standalone OpAMP Bridge. (#6006)
- `collector`: Use a `port-<number>` port name when the component name would give an invalid Kubernetes port name. (#5808)
  Component names with uppercase letters, dots or consecutive hyphens, such as `otlp/A` or `statsd/v1.2`,
  produced port names that Kubernetes does not accept, and the collector webhook rejected the configuration.
  
- `target allocator`: Apply `--annotations-filter` to the TargetAllocator generated from an OpenTelemetryCollector. (#5996)
- `target allocator`: Set default PodDisruptionBudget for TargetAllocator with per-node allocation strategy (#5974)

### Components

* [OpenTelemetry Collector - v0.165.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.165.0)
* [OpenTelemetry Contrib - v0.165.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.165.0)
* [Java auto-instrumentation - v2.34.0-1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.34.0)
* [.NET auto-instrumentation - v1.20.0-1](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.20.0)
* [Node.JS - v0.83.1-2](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.83.1)
* [Python - v0.66b3-1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.66b3)
* [Ruby - v0.1.0](https://github.com/open-telemetry/opentelemetry-ruby-instrumentation/releases/tag/v0.1.0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [PHP - 1.5.0](https://packagist.org/packages/open-telemetry/ext-opentelemetry/#1.5.0)
* [ApacheHTTPD - 1.0.4-5](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4-5](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.164.0

### 🛑 Breaking changes 🛑

- `auto-instrumentation`: Update the default .NET auto-instrumentation image to 1.20.0, which drops support for .NET 8 and .NET 9. (#5962)
  Both frameworks reached end of support upstream.
  Workloads that run on .NET 8 or .NET 9 can keep the previous version by setting
  `spec.dotnet.image` in the Instrumentation resource to
  `ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-dotnet:1.19.1`.
  
- `collector`: The OpenTelemetryCollector v1alpha1 API version is no longer served. Use v1beta1 instead. (#5037)
  Clients and tooling that explicitly use the v1alpha1 API version will receive a 404 error.
  All manifests must be updated to use `apiVersion: opentelemetry.io/v1beta1`.
  Existing objects that were stored in etcd as `v1alpha1` need to be migrated to `v1beta1`.
  On Kubernetes 1.30+, the built-in StorageVersionMigration feature handles this automatically.
  On older Kubernetes versions, manually trigger migration by reading and re-writing each object,
  for example: `kubectl get otelcol -A -o json | kubectl apply -f -`.
  As a temporary workaround, v1alpha1 can be re-enabled by editing the CRD directly:
  `kubectl patch crd opentelemetrycollectors.opentelemetry.io --type=json -p='[{"op":"replace","path":"/spec/versions/0/served","value":true}]'`.
  This change will be reverted on the next operator upgrade.
  

### 💡 Enhancements 💡

- `target allocator`: Add the `operator.targetallocator.targetsremainingattributes` feature gate to record the `opentelemetry_allocator_targets_remaining` metric per job and namespace. (#4637)
  When the gate is enabled, the operator passes `--feature-gates=targetallocator.targetsremainingattributes` to the target allocator,
  which then records the metric with `job.name` and `k8s.namespace.name` attributes instead of a single total.
  `k8s.namespace.name` is taken from the `__meta_kubernetes_namespace` label and is omitted for targets that do not have it.
  The target allocator now accepts a `--feature-gates` flag.
  

### 🧰 Bug fixes 🧰

- `collector`: Apply `spec.revisionHistoryLimit` to the collector DaemonSet in daemonset mode. (#5889)
- `auto-instrumentation`: Skip Python injection, including the init container, when the `instrumentation.opentelemetry.io/otel-python-platform` annotation value is not supported. (#5892)
  The operator added an init container that ran `cp -r "" /otel-auto-instrumentation-python`, which failed
  and stopped the pod from starting.
  
- `target allocator`: Fix `/debug/target` writing both the Bad Request and Unknown Target pages when `target_hash` is not a number. (#5896)
- `target allocator`: Apply `spec.dnsPolicy` of the TargetAllocator resource to the target allocator pod. (#5951)
- `target allocator`: Apply `spec.hostPID` of the TargetAllocator resource to the target allocator pod. (#5961)
- `target allocator`: Apply `spec.sessionAffinity` and `spec.sessionAffinityConfig` of the TargetAllocator resource to the target allocator Service. (#5965)
- `collector`: Update an existing Ingress when `spec.ingress.ingressClassName` changes. (#5890)
- `auto-instrumentation`: Apply `spec.imagePullPolicy` to the Java extension init containers. (#5893)
- `opamp`: Add the volumes from `spec.volumes` of an OpAMPBridge to the bridge deployment. (#5895)
- `target allocator`: Fix the `_link` value returned by `/jobs/{job}/targets`, which pointed to a `/debug` path that does not exist and returned 404. (#5897)

### Components

* [OpenTelemetry Collector - v0.164.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.164.0)
* [OpenTelemetry Contrib - v0.164.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.164.0)
* [Java auto-instrumentation - v2.34.0-1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.34.0)
* [.NET auto-instrumentation - v1.20.0-1](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.20.0)
* [Node.JS - v0.83.1-1](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.83.1)
* [Python - v0.66b2-6](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.66b2)
* [Ruby - v0.1.0](https://github.com/open-telemetry/opentelemetry-ruby-instrumentation/releases/tag/v0.1.0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [PHP - 1.4.2](https://packagist.org/packages/open-telemetry/ext-opentelemetry/#1.4.2)
* [ApacheHTTPD - 1.0.4-5](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4-5](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.163.0

### 💡 Enhancements 💡

- `auto-instrumentation`: Record an `InstrumentationRequestRejected` Event on a Pod that requests auto-instrumentation when the namespace has no Instrumentation resource to select. (#5855)
- `target allocator`: Add `min_version`, `cipher_suites` and `curve_preferences` to the Target Allocator HTTPS server configuration. (#5840)
  Each field is also available as a CLI flag (`--https-min-version`, `--https-cipher-suites`,
  `--https-curve-preferences`) that overrides the config file value. Curve preferences are IANA
  numeric IDs, for example 23 for secp256r1 and 29 for X25519.
  When the fields are unset the server keeps its current behaviour: TLS 1.2 with Go's default
  cipher suites and curves.
  
- `operator`: Add --tls-curve-preferences flag and TLS_CURVE_PREFERENCES env var for configuring TLS supported groups. (#5830)
- `collector`: Create namespace scoped Role/RoleBinding for k8sattributes processor when filter.namespace is set. (#5525)
- `operator`: Add related images to the bundle. (#5823)
  Related images in the bundle help to install the operator in disconnected environments.
  
- `target allocator`: Populate the Target Allocator `https` configuration from the operator's TLS profile when `--tls-configure-operands` is set. (#5844)

### 🧰 Bug fixes 🧰

- `collector`: Skip recording Kubernetes Events for dry-run admission requests. (#5738)
  Prevents spurious Events during `kubectl apply --dry-run=server` and `kubectl diff`.
  
- `collector`: Mutating webhook no longer overwrites service.telemetry when using declarative resource.attributes schema (#5207)
- `target allocator`: Carry over the target allocator `prometheusCR.denyFSAccessThroughSMs` setting when converting OpenTelemetryCollector between v1alpha1 and v1beta1. (#5904)
- `collector`: Write a collector configuration holding a literal `<<` map key to the ConfigMap instead of rejecting it. (#5866)
  The YAML encoder wrote the key unquoted, so reading the document back resolved it as a YAML 1.1
  merge key and the operator reported the configuration as unrenderable. Fixed upstream in
  go.yaml.in/yaml/v3 v3.0.6.
  
- `auto-instrumentation`: Make nginx instrumentation injection idempotent (#5810)
  Re-injecting instrumentation into the same Pod is now a no-op.
  
- `opamp`: Stop restarting and deleting collectors the bridge does not manage in operator mode. (#5616)
  Previously, a restart command from the OpAMP server also restarted collectors labeled
  `opentelemetry.io/opamp-reporting: "true"`, and adding that label to a managed collector did not
  prevent the bridge from deleting it.
  
- `operator`: Reconcile operator NetworkPolicy when API server IPs change by watching EndpointSlices. (#5559)
- `target allocator`: Remove the redundant CRD schema default on `spec.targetAllocator.mtls.tls.certificateAuthorityCertificate.configMap.key`. The operator already applies `ca.crt` when the key is omitted. (#5841)
- `auto-instrumentation`: Block upgrades to breaking instrumentation versions when the images include a digest. (#5856)
- `collector, target allocator, opamp`: Read the `app.kubernetes.io/version` label from the image tag when the image registry has a port. (#5801)
  For an image such as `localhost:5000/otel/collector:0.100.0` the label was empty, and for
  `localhost:5000/otel/collector` it was `5000/otel/collector`, which is not a valid label value.
  
- `opamp`: Set the OpAMP bridge's name from the OpAMPBridge resource name so bridges in one cluster can tell their collectors apart. (#5920)
  The generated configuration now carries `name: <OpAMPBridge name>`, so collectors labeled with a bridge's name are managed by that bridge alone. Collectors labeled `true` keep today's behavior.
  
- `cluster observability`: Add RELATED_IMAGE_CLUSTER_OBSERVABILITY_COLLECTOR environment variable mapping to populate ClusterObservabilityCollectorImage. (#5803)

### Components

* [OpenTelemetry Collector - v0.163.2](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.163.2)
* [OpenTelemetry Contrib - v0.163.2](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.163.2)
* [Java auto-instrumentation - v2.33.1-3](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.33.1)
* [.NET auto-instrumentation - v1.19.1-1](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.19.1)
* [Node.JS - v0.83.0-2](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.83.0)
* [Python - v0.66b2-4](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.66b2)
* [Ruby - v0.1.0](https://github.com/open-telemetry/opentelemetry-ruby-instrumentation/releases/tag/v0.1.0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [PHP - 1.4.2](https://packagist.org/packages/open-telemetry/ext-opentelemetry/#1.4.2)
* [ApacheHTTPD - 1.0.4-5](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4-5](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.162.0

### 🛑 Breaking changes 🛑

- `auto-instrumentation`: Block automatic NodeJS instrumentation upgrades across 0.79.0 because of breaking HTTP, network, and database semantic convention changes. (#2542)
  To upgrade, manually set spec.nodejs.image to an image using instrumentation 0.79.0 or higher. See https://github.com/open-telemetry/opentelemetry-operator/issues/2542 for migration details.

### 🚀 New components 🚀

- `auto-instrumentation`: Add support for auto-instrumentation in PHP applications. (#932)
  Auto-instrumentation in PHP applications is disabled by default in operator. Users can enable it by setting the
  `--enable-php-instrumentation` or `ENABLE_PHP_AUTO_INSTRUMENTATION` environment variable to `true` in operator
  and setting up the annotations `instrumentation.opentelemetry.io/inject-php` and `instrumentation.opentelemetry.io/otel-php-api-version`.
  For more information, please refer to the documentation.
  
- `auto-instrumentation`: Add initial version of autoinstrumentation for ruby (#3762)
  Ruby auto-instrumentation is disabled by default. Enable it with `--enable-ruby-instrumentation=true`.

### 💡 Enhancements 💡

- `collector`: Inject the cluster TLS profile's supported groups as `curve_preferences` into generated collector configurations. (#6893)
  Receivers and extensions with a `tls` block in `spec.config` now get `curve_preferences` defaulted from the
  cluster's TLS security profile `groups`, following the same defaults-only rule as `min_version` and
  `cipher_suites`: values set by the user are never overridden.
  Groups without a collector `curve_preferences` spelling are logged at operator startup and not injected.
  

### 🧰 Bug fixes 🧰

- `operator, target allocator, opamp, auto-instrumentation`: Remove the distrusted emSign root CAs from the operator, target allocator, OpAMP bridge, and Python auto-instrumentation images. (#5802)
  The operator, target allocator, and OpAMP bridge images require Alpine `ca-certificates` 20261020-r0 or later.
  The Python auto-instrumentation image requires `certifi` 2026.10.19 or later and is published as `0.66b1-3`.
  The updated CA bundle removes the distrusted eMudhra emSign roots, including `emSign ECC Root CA - G3`.
  Images are built with Go 1.27.3, which includes the `crypto/x509` security fixes released on 2026-10-19.
  
- `collector`: Include the requesting user's UID and extra fields in the SubjectAccessReviews used to check RBAC privilege escalation. (#5659)
  Authorizers that rely on these fields, such as AKS with Azure RBAC for Kubernetes Authorization, denied the check
  for users who held the required permissions.
  
- `collector, target allocator`: Use pointer for TargetAllocator Telemetry field so omitempty works correctly with encoding/json (#5695)
  Go's encoding/json does not omit zero-value structs with omitempty. The non-pointer
  TelemetryConfig field caused targetAllocator.telemetry to always be serialized during
  server-side apply, even when not set, breaking consumers that use a CRD version without
  this field.
- `collector`: Keep `service.telemetry` unchanged when the operator cannot parse it, instead of replacing it with the default Prometheus reader. (#5734)
  The collector accepts telemetry settings the operator does not parse, such as `resource.attributes`.
  Such a configuration now gets an admission warning, and no default metrics reader is added to it.
  

### Components

* [OpenTelemetry Collector - v0.162.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.162.0)
* [OpenTelemetry Contrib - v0.162.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.162.0)
* [Java auto-instrumentation - v2.32.0-1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.32.0)
* [.NET auto-instrumentation - v1.17.0-2](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.17.0)
* [Node.JS - v0.82.0-1](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.82.0)
* [Python - v0.66b1-3](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.66b1)
* [Ruby - v0.1.0](https://github.com/open-telemetry/opentelemetry-ruby-instrumentation/releases/tag/v0.1.0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [PHP - 1.4.1](https://packagist.org/packages/open-telemetry/ext-opentelemetry/#1.4.1)
* [ApacheHTTPD - 1.0.4-2](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4-2](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.161.0

### 🛑 Breaking changes 🛑

- `opamp`: Use the Kubernetes cluster ID to compute standalone OpAMP Bridge agent instance IDs. (#5689)
  - Existing standalone agents will report new instance IDs after upgrade.
  - The bridge now requires the "get" permission on the "kube-system" namespace to read the cluster ID.
  
- `collector`: Remove the deprecated `--create-rbac-permissions` CLI flag. RBAC permission creation is now exclusively autodetected at startup. (#2588)
  The flag was deprecated in v0.88.0. The operator now always autodetects whether its service account can create ClusterRoles and ClusterRoleBindings.

### 💡 Enhancements 💡

- `collector`: Add `revisionHistoryLimit` field to OpenTelemetryCommonFields to control the number of old ReplicaSets retained for Deployment and StatefulSet workloads, and for the TargetAllocator Deployment. (#0)
- `collector`: Skip the automatic `GOMEMLIMIT` and `GOMAXPROCS` environment variables when the collector config enables the `cgroup_runtime` extension. (#5651)
  The extension sets both variables from the cgroup limits and does nothing when they are already present.
  The deprecated `cgroupruntime` type name is recognized as well.
  Each variable is skipped only while its `gomemlimit.enabled` or `gomaxprocs.enabled` setting is true.
  
- `collector, target allocator`: Add `imagePullSecrets` to the OpenTelemetryCollector and TargetAllocator CRs, passed through to the pod spec of the generated workloads. A target allocator embedded in an OpenTelemetryCollector uses the collector's `imagePullSecrets`. (#4376)
- `collector`: Register the `webhook_event` receiver (alias `webhookevent`) so the operator derives its Service port from `endpoint`, which the receiver requires, and rejects a configuration that omits it. (#5631)

### 🧰 Bug fixes 🧰

- `collector`: Fix the collector defaulting webhook panicking when `receivers` or `exporters` is missing. (#5735)
  The request is now rejected by CRD validation, as it already was when no component defaults apply.
- `target allocator`: Honor the cumulative temporality preference for counters bridged from the Prometheus registry in OTLP self-telemetry. (#5700)
  Bridged counters, such as the Prometheus service discovery metrics, were converted to delta regardless of
  `temporality_preference`. They are now converted only when the preference selects delta for counters
  (`delta` or `low_memory`), and are exported as cumulative otherwise.
  
- `target allocator`: Keep the Kubernetes API server addresses in the target allocator NetworkPolicy up to date. (#5551)
  The operator now watches the EndpointSlices of the `default/kubernetes` Service and updates the target allocator
  NetworkPolicy when they change, instead of using the addresses discovered once at operator startup.
  Addresses which disappear from the EndpointSlices remain allowed for 5 minutes, to tolerate transient changes.
  The NetworkPolicy also allows egress to the `kubernetes` Service ClusterIP, and uses correct CIDRs for IPv6 addresses.
  The operator now requires the `watch` permission on `endpointslices` in the `discovery.k8s.io` API group.
  
- `operator`: Fix the `--tls-min-version` CLI flag being ignored because it was matched against the wrong flag name. (#3565)
- `sidecar`: Prevent sidecar injection into invalid pods with zero regular containers (#5737)
  Pods without containers are invalid in Kubernetes. Skipping injection allows Kubernetes to reject the invalid Pod rather than mutating it into a valid one.

### Components

* [OpenTelemetry Collector - v0.161.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.161.0)
* [OpenTelemetry Contrib - v0.161.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.161.0)
* [Java auto-instrumentation - v2.32.0-1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.32.0)
* [.NET auto-instrumentation - v1.17.0-2](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.17.0)
* [Node.JS - v0.78.0-6](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.78.0)
* [Python - v0.66b1-2](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.66b1)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4-2](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4-2](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.160.0

### 🛑 Breaking changes 🛑

- `operator, collector, target allocator`: Disable operator, collector, and target allocator network policies by default. (#5551, #5558, #5621, #5624, #5654)
  The `operator.networkpolicy` and `operand.networkpolicy` feature gates are moved back to alpha and are disabled by default.
  The generated network policies can block API server access on some clusters.
  To keep creating network policies, enable them with `--feature-gates=+operator.networkpolicy,+operand.networkpolicy`,
  or set `spec.networkPolicy.enabled: true` on individual collectors and target allocators.
  

### 🚩 Deprecations 🚩

- `auto-instrumentation`: Remove autoinstrumentation-php image definition from the repository (#932)
  The PHP autoinstrumentation image will be hosted by the packaging SIG.
  The one released image (v0.1.0) of the image in the operator registry will
  eventually be deleted. This image was never used for any functionality shipped by the operator.

### 💡 Enhancements 💡

- `collector`: Add RBAC support for extracting labels and annotations from CronJobs (and Jobs) via the `k8sattributes` processor. (#5527)
  The operator's own ServiceAccount must itself hold `get`/`list`/`watch` on `batch/jobs` and
  `batch/cronjobs` for this to take effect, since Kubernetes RBAC only lets a ServiceAccount
  grant permissions it already has. This PR also extends the operator's own ClusterRole
  accordingly (`config/rbac/role.yaml`).
  
- `collector, target allocator`: Add `enableServiceLinks` to the OpenTelemetryCollector and TargetAllocator CRs, passed through to the pod spec of the generated workloads. It defaults to true, matching the Kubernetes Pod field. (#5569)
- `operator`: Add support for Kubernetes 1.37 (#5650)

### 🧰 Bug fixes 🧰

- `auto-instrumentation`: Honor Instrumentation CRD/API json tags when loading `--config-file` (no-CRD webhook configs). (#5618)
  Operator Config fields still load with gopkg.in/yaml.v3 (yaml tags). The
  `instrumentations` block is re-parsed with sigs.k8s.io/yaml so embedded API
  types keep their json tags (for example `apacheHttpd`, `imagePullPolicy`,
  `resourceAttributes`, `valueFrom`, `volumeLimitSize`, `configPath`).
  
- `collector`: Preserve TCP and UDP protocols when generating NetworkPolicy ports. (#5611)
- `target allocator`: Use the `.svc` FQDN for the TargetAllocator endpoint injected into the collector's Prometheus receiver so it works on clusters behind an HTTP proxy. (#5586)
  The bare service name (http://<name>-targetallocator:80) does not match the standard NO_PROXY
  entries (.svc, .cluster.local), so Go routes the request through the proxy. Using
  <name>-targetallocator.<namespace>.svc matches NO_PROXY=.svc while staying compatible with
  custom cluster domains (unlike the full .svc.cluster.local endpoint reverted in #3248).
  
- `target allocator`: Restore `promhttp_metric_handler_requests_total` and `promhttp_metric_handler_requests_in_flight` on the `/metrics` endpoint when a custom gatherer is configured. (#5622)
  `#5294` switched the `/metrics` handler to `promhttp.HandlerFor` when a custom gatherer
  is set, but omitted the `InstrumentMetricHandler` wrapper that registers these two metrics.
  The handler is now built once in `NewServer` (after options are applied) using
  `InstrumentMetricHandler`, restoring the missing metrics for both code paths.
  
- `target allocator`: Watch and prune all the resources the TargetAllocator controller creates. (#5657)
  The controller now watches the resources it creates, so manual changes to them are reverted.
  It also deletes the resources it no longer needs, for example the NetworkPolicy after
  `spec.networkPolicy.enabled` is set to false, or the ServiceMonitor after
  `spec.observability.metrics.enableMetrics` is set to false.
  
- `collector`: Fix string values that look like numbers, booleans, timestamps or special floats (e.g. `"0e12"`, `".inf"`) being written unquoted to the collector ConfigMap, which made the collector read them as a different type and fail to start. (#4314)
  The ConfigMap is now rendered with the same YAML library the collector parses it with (`go.yaml.in/yaml/v3`),
  and the rendered document is checked to decode back to the values held by the CR before it is written.
  The target allocator rewrite of the Prometheus receiver no longer re-parses the rendered config, and the
  resulting ConfigMap uses the same formatting as configs without a target allocator (2-space indentation).
  
- `collector`: Detect Gateway API availability by the `HTTPRoute` kind served in `gateway.networking.k8s.io/v1` instead of the API group alone, so the operator no longer crash-loops on clusters with a partial Gateway API bundle (for example only `GatewayClass`). (#5571)
- `target allocator`: Stop assigning targets to collector pods that are being deleted. A terminating pod keeps reporting Ready until the kubelet confirms the deletion, which never happens while its node is unreachable, so its targets were never reassigned. (#5576)
- `webhook`: Configure the standalone OpenShift webhook with the environment variables required for cert-manager autodetection. (#5660)
  This allows TargetAllocator mTLS admission to discover cert-manager when the webhook is
  installed through the OpenShift/OLM deployment path.
  
- `opamp`: Only require workload patch permissions when the AcceptsRestartCommand capability is enabled, and reject restart commands when it is not. (#5573)

### Components

* [OpenTelemetry Collector - v0.160.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.160.0)
* [OpenTelemetry Contrib - v0.160.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.160.0)
* [Java auto-instrumentation - v2.31.1-2](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.31.1)
* [.NET auto-instrumentation - v1.17.0-2](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.17.0)
* [Node.JS - v0.78.0-5](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.78.0)
* [Python - v0.66b0-2](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.66b0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4-2](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4-2](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.159.0

### 🛑 Breaking changes 🛑

- `target allocator`: Add `none` as an explicit filter strategy and preserve explicitly configured empty strategies. (#5444)
  The Go type of `TargetAllocatorSpec.FilterStrategy` changed to a pointer so typed clients can
  distinguish an unset strategy from an explicitly configured value. The legacy empty value remains
  accepted as an alias for disabling filtering, but new configurations should use `none`.
  The Target Allocator now rejects any other value of `filter_strategy` on startup, and normalizes
  the empty value to `none` when loading its configuration.
  

### 💡 Enhancements 💡

- `collector`: Add `resizePolicy` to the OpenTelemetryCollector CR to control how the primary container responds to in-place resource resizes. (#5501)
- `opampbridge`: Add explicit proxy configuration for OpAMP Bridge server connections. (#5351)
- `target allocator`: Add an `allocation_strategy_config` section to the target allocator configuration, allowing the per-node fallback strategy to be set via `allocation_strategy_config.per_node.fallback_strategy.name`. (#5183)
  The top-level `allocation_fallback_strategy` option is now deprecated in favor of the new
  strategy-specific configuration. When both are set, the strategy-specific option takes precedence.
  
- `target allocator`: Add API fields to configure the TargetAllocator's OTLP self-telemetry export. (#5047)
  Adds `spec.targetAllocator.telemetry.metrics.readers` on the OpenTelemetryCollector CR and
  `spec.telemetry.metrics.readers` on the TargetAllocator CR. The schema mirrors the OTel
  declarative configuration spec. The operator renders these
  fields into the TargetAllocator ConfigMap consumed by the binary-side OTLP self-telemetry
  support.
  When the `operand.networkpolicy` feature gate is enabled, the TargetAllocator's generated
  NetworkPolicy now leaves egress unrestricted if self-telemetry export is configured, since
  its destination can be an arbitrary (often external) endpoint that can't be scoped with a
  NetworkPolicy IPBlock/selector.
  

### 🧰 Bug fixes 🧰

- `collector`: Report a `Ready=False` status condition and a Warning event on the OpenTelemetryCollector when the referenced TargetAllocator cannot be fetched or the collector manifests cannot be built, instead of only logging the error in the operator. (#4296)
- `collector`: Detect changes to the immutable StatefulSet `podManagementPolicy` field so the collector StatefulSet is recreated instead of failing reconciliation with a forbidden update error. (#4203)
- `operator`: Resolve the operator's own Deployment through pod owner references instead of a hardcoded name, so the operator NetworkPolicy no longer crashes the operator or selects no pods when installed with custom names (e.g. via the Helm chart). (#5493)
- `operator`: Add API server discovery fallback to env vars and guard CSV controller on non-OLM clusters. (#5493)
  When EndpointSlice discovery fails, the operator now falls back to KUBERNETES_SERVICE_HOST
  and KUBERNETES_SERVICE_PORT environment variables for API server discovery. The CSV webhook
  controller is skipped on clusters without OLM (operators.coreos.com CRDs not present).
  
- `opamp`: Rebuild the OpAMP Bridge's applied-keys tracking from cluster state on startup, so a remote config that drops a collector after a bridge restart correctly deletes it. (#5445)

### Components

* [OpenTelemetry Collector - v0.159.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.159.0)
* [OpenTelemetry Contrib - v0.159.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.159.0)
* [Java auto-instrumentation - v2.31.1-1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.31.1)
* [.NET auto-instrumentation - v1.16.0-1](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.16.0)
* [Node.JS - v0.78.0-2](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.78.0)
* [Python - v0.65b0-3](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.65b0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4-1](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4-1](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.158.0

### 💡 Enhancements 💡

- `operator, collector, target allocator`: Enable operator, collector, target allocator network policies by default. (#5394)
  Feature gate `operator.networkpolicy` and `operand.networkpolicy` are promoted to beta, and enabled by default.
  These feature gates create network policies for the operator and operand components.

- `auto-instrumentation`: Apache and nginx instrumentations forward Spec env vars to attach init containers so kubelet can expand $(VAR) references in exporter endpoints. (#5333)
- `collector`: promote the operator.collector.usedefaulttelemetryshape feature gate to stable, so the operator-injected Prometheus telemetry reader always uses collector defaults for without_type_suffix, without_units, and without_scope_info (#5075)
  The gate is now stable and can no longer be disabled. Users wanting the
  pre-v0.154.0 metric name shape should explicitly set
  `without_type_suffix`, `without_units`, and `without_scope_info` to `false`
  in their collector configuration. The gate will be removed in a future release.
- `collector`: moves operator.golang.flags to stable setting GOMEMLIMIT and GOMAXPROCS automatically (#5455)

### 🧰 Bug fixes 🧰

- `collector`: Fix the automatic-upgrade routine binding two Prometheus readers to the same port when a collector already uses `service.telemetry.metrics.readers`. (#5416)
  When an OpenTelemetryCollector already configured `service.telemetry.metrics.readers`
  (added by earlier defaulting), the automatic version-upgrade routine still backfilled the
  older, deprecated `address` field for it. The 0.122.0 upgrade step then migrated `address`
  into a new reader, leaving two readers bound to the same host:port. The collector then
  failed to start with "address already in use". The 0.111.0 step now skips backfilling
  `address` when `readers` is already configured, and the 0.122.0 step now skips adding a
  reader for `address` if an equivalent one already exists.
- `collector`: Add PersistentVolume and PersistentVolumeClaim RBAC rules for k8s_cluster receiver automatic RBAC generation. (#5421)
- `auto-instrumentation`: Default `OTEL_METRICS_EXPORTER` to `otlp` for Node.js auto-instrumentation so metrics are exported without extra configuration. (#3768)
  The Node.js SDK only initializes its metrics pipeline when a metric reader is configured, and the
  webhook was not setting one. As a result, metrics silently stopped being exported for anyone relying
  on the previous default behavior. The webhook now sets `OTEL_METRICS_EXPORTER=otlp` by default,
  matching the existing behavior for Python auto-instrumentation, unless the user already set it.
  

### Components

* [OpenTelemetry Collector - v0.158.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.158.0)
* [OpenTelemetry Contrib - v0.158.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.158.0)
* [Java auto-instrumentation - v2.30.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.30.0)
* [.NET auto-instrumentation - v1.16.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.16.0)
* [Node.JS - v0.78.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.78.0)
* [Python - v0.64b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.64b0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.157.0

### 💡 Enhancements 💡

- `target allocator`: Allow enabling mTLS between the target allocator and the collector using user-provided certificate Secrets, without requiring cert-manager. (#3982)
  When `spec.targetAllocator.mtls.useCertManager` is set to `false`, the new `mtls.tls` block
  references user-provided certificates. The CA certificate may be sourced from either a Secret or a
  ConfigMap (`certificateAuthorityCertificate.secret` / `.configMap`). The target allocator's server
  certificate and the collector's client certificate each reference their certificate and private key
  independently, so the certificate and key may live in different Secrets. Data keys default to
  `tls.crt`, `tls.key` and `ca.crt` and can be overridden per reference. The CA reference is required
  in this mode.
  
- `operator`: Add support for Kubernetes 1.36 (#5354)

### 🧰 Bug fixes 🧰

- `target allocator`: Seed Prometheus's scrape labels (`job`, `__scheme__`, `__metrics_path__`, `__scrape_interval__`, `__scrape_timeout__`, `__param_*`) before relabel filtering, so keep/drop rules referencing them make the same decisions as Prometheus instead of silently dropping or over-allocating targets (#5246)
  The seeded labels also feed the target identity hash, matching Prometheus's post-relabel label partition more closely. With the `relabel-config` filter strategy enabled, existing targets are re-allocated once on upgrade because their hashes change. The served (pre-relabel) target labels are unchanged.
  

### Components

* [OpenTelemetry Collector - v0.157.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.157.0)
* [OpenTelemetry Contrib - v0.157.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.157.0)
* [Java auto-instrumentation - v2.30.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.30.0)
* [.NET auto-instrumentation - v1.16.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.16.0)
* [Node.JS - v0.78.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.78.0)
* [Python - v0.64b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.64b0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.157.0

### 💡 Enhancements 💡

- `auto-instrumentation`: The `autoinstrumentation-dotnet` image now bundles the correct native profiler for the platform it is pulled for, fixing arm64 support (the image was already published for arm64 but always contained amd64 binaries). (#3270)
- `operator-opamp-bridge`: Adds support for the OpAMP capability AcceptsRestartCommand to the operator's OpAMP bridge, allowing the operator to restart the collector when requested by an OpAMP server. (#5306)
- `operator-opamp-bridge`: Add an `opentelemetry.io/opamp.bridge.mode` non-identifying OpAMP AgentDescription attribute so servers can distinguish operator and standalone bridge clients. (#5423)
- `operator-opamp-bridge`: Report the operator-opamp-bridge's own build version as `service.version` in its OpAMP AgentDescription, instead of always sending an empty string. (#5360)
- `collector`: Add support for setting `sessionAffinity` and `sessionAffinityConfig` on the Services created for the Collector (#4455)
- `target allocator`: Support exporting the TargetAllocator's self-telemetry metrics via OTLP, in addition to the Prometheus /metrics endpoint. (#5047)
  Configure it under `spec.targetAllocator.telemetry.metrics.otlp` (OpenTelemetryCollector CR) or
  `spec.telemetry.metrics.otlp` (TargetAllocator CR), with endpoint, protocol (grpc/http), temporality,
  headers, TLS and export interval/timeout. Metrics registered directly on the Prometheus registry
  (Prometheus service discovery, Go runtime and process collectors) are bridged into the OTLP export
  so the Prometheus endpoint and OTLP expose the same metric set.
  

### 🧰 Bug fixes 🧰

- `cluster-observability`: Fix dependencies required by the bundled agent and cluster Collector configurations (#3821, #3818)
  Follow-ups to the initial ClusterObservability framework so generated
  Collectors start cleanly across supported distributions:
    - Use K8s Collector distribution for the agent and cluster Collectors,
      defaulting to the operator's Collector version and supporting the
      `--clusterobservability-collector-image` override. Apply matching version
      labels and canonical component IDs.
    - Inject `K8S_NODE_NAME`, which the bundled `kubelet_stats` receiver uses
      for its endpoint.
    - Report cluster Collector readiness from its StatefulSet so
      `ClusterObservability` does not remain `Pending` after the workload is ready.
    - Mount the host root at `/hostfs` for `host_metrics` and exclude virtual
      and container-runtime filesystems that cannot be scraped reliably.
    - On OpenShift, run the agent under the generated `spc_t` SCC so `file_log`
      can read root-owned container logs under `/var/log/pods`.
    - On OpenShift, verify kubelet TLS with the platform serving CA.
    - Point generated `Instrumentation` resources to the agent's OTLP/HTTP port
      because auto-instrumentation SDKs commonly use `http/protobuf`.
  
- `collector`: Fix OpenShift collector dashboard (#5342)
  The collector v0.155.0 renamed the deprecated `otelcol_processor_accepted_*`/`dropped_*`/`refused_*` metrics
  to `otelcol_processor_memory_limiter_*` (https://github.com/open-telemetry/opentelemetry-collector/issues/11203).
  The dashboard queries have been updated to use the new metric names.
  
- `collector`: Register the snake-case spellings of several renamed receivers (`kubelet_stats`, `k8s_objects`, `resource_detection`, `fluent_forward`, `tcp_log`, `udp_log`, `ssh_check`, `cloud_foundry`, `http_check`, `flink_metrics`) alongside their original spellings when generating RBAC and service ports from a Collector CR, so either spelling produces the same result. (#5317)
  These components were renamed to snake_case in opentelemetry-collector-contrib
  (#47957 kubeletstats, #47440 k8sobjects, #48525 resourcedetection, #47930
  fluentforward, #47369 tcplog, #47370 udplog, #47515 sshcheck, #47932
  cloudfoundry, #47505 httpcheck, #47929 flinkmetrics) while keeping the
  original names accepted, but the operator only recognized one spelling per
  component, so configs using the other spelling got no RBAC/ports or the
  wrong service port name. This extends the k8s_attributes fix (#4983) to
  the remaining renamed components, and makes `NewScraperParser` accept
  aliases so future renames of this kind are a one-line fix.
  
- `target allocator`: Fix collector mtls with a TargetAllocator CR (#4297)
  This only affected collectors associated with a TargetAllocator CR whose name differs from the
  collector's, e.g. via the `opentelemetry.io/target-allocator` label, causing them to address the
  wrong hostname (and TLS certificate) once mTLS was enabled.
  
- `target allocator`: Refresh stale Prometheus meta labels (e.g. `__meta_kubernetes_pod_name`) on rediscovered targets whose address is unchanged (#4839)
  Target identity is deliberately hashed without meta labels, since Prometheus discards them after
  relabeling. But because the allocator's target map is keyed by that same hash, a rediscovered
  target whose address is unchanged (e.g. a hostNetwork DaemonSet pod after a restart) was never
  recognized as changed, so its stale meta labels persisted until target-allocator itself restarted.
  
- `collector`: Fix operator crash on startup when Gateway API CRDs are not installed by moving gatewayv1 scheme registration to be gated on autodetect result. (#5357)
- `auto-instrumentation`: Apply security context to Java extension init containers (#5335)
  Extension init containers injected alongside the Java agent were not receiving
  a security context. This affected both the explicit `spec.initContainerSecurityContext`
  field on the Instrumentation CR and the fallback behaviour that inherits the
  security context from the instrumented application container. Only the main
  `opentelemetry-auto-instrumentation-java` init container was having its security
  context set; extension containers were always created with a nil security context.
  This caused admission failures on clusters with policies that require all
  containers to drop capabilities or disallow privilege escalation (e.g. OPA
  Gatekeeper). The security context is now applied to all Java-related init
  containers at construction time.
  
- `target allocator`: Propagate the TargetAllocator CR's metadata annotations to all resources created for it, and restrict `podAnnotations` to the pod template (#4393)
  This aligns the TargetAllocator with the OpenTelemetryCollector behavior: CR metadata annotations now land
  (respecting the annotations filter) on the Deployment, Service, ConfigMap, ServiceAccount, ServiceMonitor,
  PodDisruptionBudget and NetworkPolicy, while `podAnnotations` is no longer copied to the NetworkPolicy and
  PodDisruptionBudget.
  

### Components

* [OpenTelemetry Collector - v0.157.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.157.0)
* [OpenTelemetry Contrib - v0.157.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.157.0)
* [Java auto-instrumentation - v2.30.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.30.0)
* [.NET auto-instrumentation - v1.16.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.16.0)
* [Node.JS - v0.78.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.78.0)
* [Python - v0.64b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.64b0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.156.0

### 🧰 Bug fixes 🧰

- `collector`: Honor `spec.observability.metrics.disablePrometheusAnnotations: true` on update by removing the operator-stamped prometheus.io annotations from the pod template, not just stopping new ones from being added. (#5043)
  Previously the pod-template mutate path preserved any annotation that
  existed on the current resource but was absent from the desired render,
  so toggling disablePrometheusAnnotations from false to true on an
  existing OpenTelemetryCollector left the prometheus.io/scrape, port,
  and path annotations stuck on the rolled pods. The operator now stamps
  an ownership marker (operator.opentelemetry.io/prometheus-annotations-added)
  whenever it adds one of the default prometheus.io/* annotations, and
  the mutate path strips those annotations only when the marker is
  present on the existing pod template. This preserves prometheus.io/*
  annotations the user set out of band on the same collector.
  

### Components

* [OpenTelemetry Collector - v0.156.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.156.0)
* [OpenTelemetry Contrib - v0.156.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.156.0)
* [Java auto-instrumentation - v2.29.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.29.0)
* [.NET auto-instrumentation - v1.16.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.16.0)
* [Node.JS - v0.78.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.78.0)
* [Python - v0.64b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.64b0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.155.0

### 🧰 Bug fixes 🧰

- `operator`: Fix NetworkPolicy and operand network policy defaulting when webhooks run in a separate deployment. (#5288)
- `collector`: Collectors with persistent storage no longer fail with "permission denied" on OpenShift when running under a permissive SCC such as anyuid. (#5224)
  On OpenShift, the restricted SCC injects fsGroup from the namespace range, but
  permissive SCCs (e.g. anyuid) do not. The controller now defaults
  podSecurityContext.fsGroup from the namespace's supplemental-groups or UID range
  annotation when no explicit fsGroup is configured. An explicitly set fsGroup is
  never overwritten.
  

### Components

* [OpenTelemetry Collector - v0.155.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.155.0)
* [OpenTelemetry Contrib - v0.155.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.155.0)
* [Java auto-instrumentation - v2.29.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.29.0)
* [.NET auto-instrumentation - v1.16.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.16.0)
* [Node.JS - v0.78.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.78.0)
* [Python - v0.64b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.64b0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.154.0

### 🛑 Breaking changes 🛑

- `collector`: Promote the operator.collector.usedefaulttelemetryshape feature gate to beta. The operator-injected Prometheus telemetry reader now uses collector defaults by default — metric names from operator-managed collectors no longer carry type suffixes, units, or scope_info. (#5075)
  Users wanting the pre-v0.154.0 metric name shape can disable the gate via --feature-gates=-operator.collector.usedefaulttelemetryshape, or pin without_type_suffix/without_units/without_scope_info to false explicitly under spec.config.service.telemetry. The gate will be promoted to stable and removed in a future release.
  

### 💡 Enhancements 💡

- `collector`: Add status.observedGeneration and status.conditions support for OpenTelemetryCollector resources. (#4312)
- `operator`: Add pod-webhook subcommand for running a standalone pod mutation webhook (#5010)
  The operator binary now supports a `pod-webhook` subcommand that runs only the pod mutation
  webhook (auto-instrumentation and sidecar injection) without the controllers. This enables
  deploying the webhook separately.
  
- `opampbridge`: Add TLS configuration support to the OpAMP Bridge, including options to disable TLS or skip certificate verification. (#4921)
- `opamp`: Allow standalone OpAMP bridge agents to configure per-agent non-identifying attributes. (#5245)
- `opamp-bridge`: Make standalone OpAMP Bridge manifests and runtime permissions friendlier for OpenShift and namespaced RBAC. (#5277)
- `operator`: Add standalone pod webhook deployment for High Availability on OpenShift (#5010)
  On OpenShift with OLM, the pod mutation webhook (auto-instrumentation and sidecar injection)
  is now deployed as a standalone Deployment with 2 replicas by default, enabling HA.
  
  **OpenShift with OLM:**
  - The standalone webhook deployment is managed by OLM via the CSV
  - Default: 2 replicas for HA
  - Pod anti-affinity spreads replicas across different nodes
  - PodDisruptionBudget with maxUnavailable: 1 ensures availability during node maintenance
  - Only scaling down is supported via `OPENSHIFT_WEBHOOK_REPLICAS` env var in the Subscription (0 or 1)
  - TLS certificates are automatically provisioned by OLM
  - Automatic cleanup when operator is uninstalled (OLM garbage collection)
  
  **Kubernetes (community bundle):**
  - No change - pod webhook continues to run as part of the operator deployment
  
- `opamp-bridge`: OpAMP Bridge standalone mode (#4913)
  Standalone mode for OpAMP Bridge allows users to manage collector configuration from a remote
  OpAMP server without the need to deploy full Otel Operator.
  
- `operator`: Move all webhooks to the dedicated webhook deployment. (#5010)
  This change moves remaining webhooks (defaulting, validating for: Collector, TargetAllocator, Instrumentation, OpAMPBridge) to the dedicated webhook deployment. 
  Previously, only the pod mutation webhook was served by the webhook deployment, while the other webhooks were served by the controller-manager.
  The dedicated webhook deployment is opt-in and enabled by default only on OpenShift with OLM.
  

### 🧰 Bug fixes 🧰

- `target allocator`: Fix silent target loss when group labels are present in static_configs by sorting labels globally in processTargetGroups. (#4967)
  ScratchBuilder.Labels() serializes labels in insertion order. When group labels sort
  alphabetically after target labels (e.g. vendor > __address__), Labels.Get() early
  termination returns empty, causing hash collisions that silently drop targets.
  
- `auto-instrumentation`: Use MergeFrom patch for Instrumentation blocked-versions status to avoid overwriting unrelated status fields. (#5243)
- `target allocator`: Accept a prometheus receiver that only declares `target_allocator:` without a `config:` block. (#2998)
  When the prometheus receiver is configured with only a `target_allocator:` block and no `config:`,
  reconciliation previously failed with `no prometheusConfig available as part of the configuration`.
  The target allocator supplies scrape configuration externally in this mode (e.g. via discovered
  PrometheusCR objects), so the operator now skips the scrape_configs cleanup when no `config:`
  block is present. The webhook validator likewise permits this shape.
  

### Components

* [OpenTelemetry Collector - v0.154.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.154.0)
* [OpenTelemetry Contrib - v0.154.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.154.0)
* [Java auto-instrumentation - v2.28.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.28.1)
* [.NET auto-instrumentation - v1.15.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.15.0)
* [Node.JS - v0.77.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.77.0)
* [Python - v0.64b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.64b0)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.153.0

### 🛑 Breaking changes 🛑

- `api`: Move apis package to a separate sub-module (#4362)
  - `Yaml` standalone functions in `internal/otelconfig` is moved to a methods on `*Config` (package `apis/v1beta1`)
  - Move `CheckTargetAllocatorPrometheusCRPolicyRules` from `apis/v1beta1/targetallocator_rbac.go` to `internal/webhook/targetallocator_rbac.go` + rename it to `checkTargetAllocatorPrometheusCRPolicyRules`.
  - `OpenTelemetryCollector` is not implementing the `Convertible` interface from `sigs.k8s.io/controller-runtime/pkg/conversion`, but implements 2 helper function the achieve the same functionality:
    - OtelColConvertTo(otc *OpenTelemetryCollector, dstRaw any) error
    - OtelColConvertFrom(otc *OpenTelemetryCollector, srcRaw any) error
  - Move `apis` package to a dedicated sub-module.
  
- `target allocator`: The `operator.targetallocator.mtls` feature gate has been removed. mTLS is now configured per-CR via `spec.mtls.enabled` on the TargetAllocator or Collector resource. (#5136)
  Set `spec.mtls.useCertManager: false` to provide your own TLS secrets instead of having cert-manager provision them.
  

### 💡 Enhancements 💡

- `collector`: Add optional `spec.command` to OpenTelemetryCollector to override the collector container entrypoint (#3188)
  `spec.command` is a `[]string` matching `Pod.spec.containers[].command`.
  
- `target allocator`: Add allowInsecureAuthSecrets option to serve auth secret values over plain HTTP without mTLS (#3746)
  Adds a new allowInsecureAuthSecrets field to both the TargetAllocator CRD and the
  embedded TargetAllocator in the OpenTelemetryCollector CRD. When enabled, auth secret
  values (e.g. basicAuth passwords) are served over plain HTTP instead of being masked.
  This is useful when transport security is handled by a service mesh or equivalent.
  

### 🧰 Bug fixes 🧰

- `must-gather`: Fix must-gather output to produce omc-compatible directory layout and correct YAML serialization (#4965)
  Previously collected files used a per-collector directory with kind-prefixed filenames (e.g. `namespaces/<ns>/<collector-name>/deployment-<name>.yaml`),
  which omc cannot parse. Output now follows the standard omc layout (`namespaces/<ns>/<api-group>/<resource-plural>/<name>.yaml`).
  Also fixes missing apiVersion/kind fields in serialized YAML, incorrect default output directory, and adds collection of CRDs and OpAMPBridge resources.
  
- `opamp`: Skip OpenTelemetryCollector instances with a non-nil DeletionTimestamp when building EffectiveConfig (#5170)
  ListInstances returns objects with DeletionTimestamp set until finalizers complete.
  Reporting them as effective races with the bridge's own Delete calls in applyRemoteConfig.
  
- `collector`: Fix Service reconciliation to propagate trafficDistribution, internalTrafficPolicy, ipFamilies, and ipFamilyPolicy changes (#5141)

### Components

* [OpenTelemetry Collector - v0.153.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.153.0)
* [OpenTelemetry Contrib - v0.153.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.153.0)
* [Java auto-instrumentation - v2.28.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.28.1)
* [.NET auto-instrumentation - v1.15.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.15.0)
* [Node.JS - v0.76.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.76.0)
* [Python - v0.63b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.63b1)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.152.0

### 🛑 Breaking changes 🛑

- `api`: Move config parsing and CRD metrics from apis to internal package (#4362)
  - Methods on `*Config` (package `apis/v1beta1`) converted to standalone functions in `internal/otelconfig`, now taking `*v1beta1.Config` as the first parameter:
      - GetEnabledComponents, GetReceiverPorts, GetExporterPorts, GetExtensionPorts, GetReceiverAndExporterPorts, GetAllPorts, GetEnvironmentVariables, GetAllRbacRules, ApplyDefaults, GetLivenessProbe, GetReadinessProbe, GetStartupProbe, Yaml, NullObjects
  - Methods on `*Service` converted to functions in `internal/otelconfig`:
      - MetricsEndpoint, GetTelemetry
      - ApplyDefaults → renamed to ServiceApplyDefaults
  - Method on `*Telemetry` converted to function:
      - ToAnyConfig → renamed to TelemetryToAnyConfig
  -  Functions moved from `apis/v1beta1` to `internal/metrics` with renames:
      - BootstrapMetrics → Bootstrap
      - NewMetrics(prv, ctx, cl) → New(ctx, prv, cl) (parameter reorder: ctx now first)
  - Types moved out of `apis/v1beta1`:
      - MetricsConfig, Telemetry → internal/otelconfig
      - Metrics → internal/metrics
  

### 💡 Enhancements 💡

- `target allocator`: Add support for dropping ServiceMonitor/PodMonitor endpoints that reference arbitrary files (#5104)
- `auto-instrumentation`: Allow to run the mutating webhook using static configuration, without the need for CRDs. (#4201)
  
  With this change, you can deploy the manager as a mutating webhook without setting up a v1alpha1.Instrumentation custom resource
  or the v1alpha1.Instrumentation CRD.
  
  Instead, you can now set up instrumentation by configuring the manager via its config file with these settings:
  ```yaml
    ignore-missing-collector-crds: true 
    enable-instrumentation-crds: false # Ignore that the CRD is not registered.
    enable-multi-instrumentation: false
    instrumentations: # Static configuration for our instrumentation
      spec:
        exporter:
          endpoint: http://collector.default.svc:4318
        propagators:
          - tracecontext
          - baggage
          - b3
        java:
          image: "java-autoinstrumentation:dev"
  ```
  
- `target allocator`: Improve the error message when the target allocator is enabled but the Prometheus receiver is not named exactly "prometheus". (#5017)
  
  When only named instances such as "prometheus/otelcol" are present, the error now lists them and explains that a receiver named exactly "prometheus" is required.
  

### 🧰 Bug fixes 🧰

- `collector`: Remove unnecessary RBAC permissions from the events receiver. (#5073)
- `collector`: Fix when configuring a gRPC port for the `jaeger_query` extension, the `collector-extension` Service only generates an HTTP port and is missing the gRPC port. (#4912)
- `collector`: Explicitly set without_type_suffix, without_units, and without_scope_info to false on the operator-injected Prometheus telemetry reader. (#5075)
  
  Preserves historical metric names. Without this, users upgrading to a collector containing open-telemetry/opentelemetry-collector#15027 would see operator-managed collector metric names silently change shape. Added alpha feature gate operator.collector.usedefaulttelemetryshape (off by default) to opt into collector defaults instead. The gate will be promoted to beta (on by default) in a future release.
  
- `target allocator`: Fix scrapeClass tlsConfig fields being silently dropped in target allocator config. (#5101)
  
  scrapeClasses with tlsConfig like the following had their TLS fields silently dropped
  when passed to the target allocator:
    scrapeClasses:
      - name: tls-config
        tlsConfig:
          caFile: /scrapeclass-ca.pem
          insecureSkipVerify: true
  
- `collector`: Restrict automatic RBAC from users without the necessary permissions (#5105)
  
  If the operator has permission to create ClusterRoles and ClusterRoleBindings, it sets up RBAC
  for collectors automatically based on their configuration.
  If a user tries to create an OpenTelemetryCollector whose permissions would be automatically
  generated this way, and the user doesn't have the permissions themselves, it will be rejected.
  If the collector tries to use an existing ServiceAccount, only the permissions missing from
  that ServiceAccount are checked this way.
  
- `collector`: Skip provisioning Services, Ingress, NetworkPolicy, and HPA for sidecar mode collectors since the operator does not control the Pod lifecycle in that mode. PodMonitors are still provisioned when metrics are enabled. (#4934)

### Components

* [OpenTelemetry Collector - v0.152.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.152.0)
* [OpenTelemetry Contrib - v0.152.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.152.0)
* [Java auto-instrumentation - v2.28.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.28.1)
* [.NET auto-instrumentation - v1.15.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.15.0)
* [Node.JS - v0.76.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.76.0)
* [Python - v0.63b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.63b1)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.151.0

### 🛑 Breaking changes 🛑

- `auto-instrumentation`: Update default Java auto-instrumentation version from 1.33.6 to 2.27.0 (#4996)
  This is a breaking change due to HTTP semantic convention changes between versions.
  Existing Instrumentation CRs using a 1.x.x version will NOT be automatically upgraded.
  To upgrade, manually update the image in your Instrumentation CR after reviewing the migration guide.
  See https://github.com/open-telemetry/opentelemetry-operator/issues/2542 for details.
  

### 💡 Enhancements 💡

- `target allocator`: Add `secretNamespaces` field to PrometheusCR configuration to make the namespaces watched for secrets configurable instead of hardcoding to the collector namespace. (#4999)
  Previously, the Target Allocator always watched the collector namespace for secrets used in
  ServiceMonitor/PodMonitor basicAuth and other secret references. Now, the namespaces to watch
  for secrets can be explicitly configured via `spec.prometheusCR.secretNamespaces`.
  If not configured, no namespaces are watched for secrets.
  
- `operator`: Split kubebuilder RBAC markers and restrict pod permissions to get/list/watch only (#3156)
  The operator does not create, update, patch, or delete Pod objects directly;
  pods are managed by Deployment, DaemonSet, and StatefulSet controllers.
  Also reduced targetallocators/finalizers to only the `update` verb.
  
- `target allocator`: Introduce kustomizaton manifests for standalone deployment (#4945)

### 🧰 Bug fixes 🧰

- `auto-instrumentation`: Validate `spec.apacheHttpd.configPath` and `spec.nginx.configFile` more strictly for Instrumentations (#4925)
  Values from `Instrumentation.spec.apacheHttpd.configPath` and `Instrumentation.spec.nginx.configFile`
  are now passed to init container scripts as positional arguments instead of being concatenated into
  the shell command string, so they are no longer parsed by the shell. They're also restricted to usual Unix
  path characters and limited to 256 characters.
  

### Components

* [OpenTelemetry Collector - v0.151.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.151.0)
* [OpenTelemetry Contrib - v0.151.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.151.0)
* [Java auto-instrumentation - v2.27.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v2.27.0)
* [.NET auto-instrumentation - v1.15.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.15.0)
* [Node.JS - v0.75.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.75.0)
* [Python - v0.62b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.62b1)
* [Go - v0.24.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.24.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.150.0

### 🛑 Breaking changes 🛑

- `auto-instrumentation`: Update default .NET auto-instrumentation version from 1.2.0 to 1.15.0 (#4996)
  This update addresses security vulnerabilities in versions older than 1.15.0 (CVE-2026-40894, GHSA-g94r-2vxg-569j).
  This is a breaking change due to HTTP semantic convention changes between versions.
  Existing Instrumentation CRs using version 1.2.0 will NOT be automatically upgraded.
  To upgrade, manually update the image in your Instrumentation CR after reviewing the migration guide.
  See https://github.com/open-telemetry/opentelemetry-operator/issues/2542 for details.
  

### 💡 Enhancements 💡

- `operator`: Expose watch-namespace scope via the `--watch-namespace` CLI flag and the `watch-namespace` config file field. The `WATCH_NAMESPACE` environment variable continues to work. (#4379)
- `auto-instrumentation`: Add `spec.initContainerSecurityContext` to the Instrumentation CRD so users can explicitly set the security context of the auto-instrumentation init containers (Java, NodeJS, Python, DotNet, Apache HTTPD, Nginx). Add `spec.go.securityContext` for overriding the Go sidecar's defaults. (#4894)
  When unset, existing behavior is preserved — init containers inherit the security context
  of the first application container being instrumented, and the Go sidecar keeps the hardcoded
  defaults required for eBPF (Privileged, RunAsUser: 0). Setting either field explicitly lets
  restricted PSA environments declare the exact capabilities they want.
  
- `auto-instrumentation`: Allow instrumentation upgrades to be blocked for versions containing major breaking changes. (#4646, #2542)
  Some instrumentation upgrades involve major breaking changes. The operator can't help with those, but it can
  alert the user about them. This change makes this possible. It will also allow us to set the latest version
  for new Instrumentation resources by default.
  See https://github.com/open-telemetry/opentelemetry-operator/issues/2542 for the primary example.
  

### Components

* [OpenTelemetry Collector - v0.150.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.150.0)
* [OpenTelemetry Contrib - v0.150.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.150.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.15.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.15.0)
* [Node.JS - v0.73.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.73.0)
* [Python - v0.61b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.61b0)
* [Go - v0.23.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.23.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.149.0

### 💡 Enhancements 💡

- `collector`: Add support for Gateway API HTTPRoute creation via OpenTelemetryCollector CR (#4361)
- `operator`: Added hostAliases support for OpenTelemetryCollector and TargetAllocator pods (#896)
- `collector`: Support RBAC generation for `k8s_leader_elector` extension (#4802)
  Automatically generates a ClusterRole with permissions to manage `leases` in the `coordination.k8s.io` API group for leader election among multiple collector replicas.
  
- `collector`: Add TLS security profile injection for health_check and jaeger_query extensions (#4871)
  When a TLS profile is configured on the cluster, the operator now injects min_version and cipher_suites
  into health_check and jaeger_query extension configs
  

### 🧰 Bug fixes 🧰

- `auto-instrumentation`: Fix instrumentation init container security context (#4848)
- `auto-instrumentation`: Fix duplicated container names validation to allow the same container name across different language instrumentations. (#4357)
- `operator`: Fix AnyConfig.DeepCopyInto performing shallow copy, causing TargetAllocator Deployment infinite reconciliation loop (#4950)
  AnyConfig.DeepCopyInto used maps.Copy which only copied top-level map entries, leaving nested
  maps as shared references. When ApplyDefaults injected TLS profile settings (min_version) into
  the collector's scrape config, it mutated the informer cache through the shared reference. This
  caused the TargetAllocator config hash to alternate between two values on every reconciliation,
  triggering an infinite Deployment update loop. The fix uses JSON round-tripping for a true deep copy.
  
- `opamp`: Fix nil pointer dereference in OpAMP Bridge when validating a remote collector config that omits the `processors` section (#4970)
  `v1beta1.Config.Processors` is an optional `*AnyConfig`, but `validateComponents` dereferenced it unconditionally.
  When a remote config without a `processors` section is applied through a bridge that had `componentsAllowed`
  configured, it panicked and pod restarted. The nil case is now skipped during validation.
  
- `operator`: Add missing RBAC permission for events.k8s.io API group (#4950)
  The operator uses k8s.io/client-go/tools/events which targets the events.k8s.io API group,
  but the ClusterRole only granted permission for the core API group. This caused "Server rejected
  event" errors when recording events on managed resources in other namespaces.
  
- `collector`: Register the `k8s_attributes` spelling alongside `k8sattributes` when generating RBAC from a Collector CR so either processor name produces the pods/replicasets/etc. permissions the processor needs. (#4922)
  The underlying processor was renamed to snake_case in
  open-telemetry/opentelemetry-collector-contrib#45901 while keeping the
  original spelling accepted, but the operator only parsed the camel form
  and emitted no RBAC for configs using the new name.
  
- `collector`: Generate RBAC for the k8s_attributes processor under its snake_case spelling, matching the camelCase k8sattributes it was renamed from. (#4922)
- `collector`: Expose prometheus receiver api_server port on collector Service and NetworkPolicy (#4949)
- `auto-instrumentation, opamp, target allocator`: Fix Env slice aliasing in Apache HTTPD, Nginx, OpAMP Bridge, and Target Allocator container builders when the spec slice has spare backing-array capacity (#4954)
- `collector`: Remove the kubebuilder default from the sts pod management policy field so it can be properly `omitempty` (#4875)
  This field should not be set on deployment or daemonset collectors.

### Components

* [OpenTelemetry Collector - v0.149.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.149.0)
* [OpenTelemetry Contrib - v0.149.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.149.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.73.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.73.0)
* [Python - v0.61b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.61b0)
* [Go - v0.23.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.23.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.148.0

### 💡 Enhancements 💡

- `collector`: make the statefulset PodManagementPolicy configurable (#4875)

### Components

* [OpenTelemetry Collector - v0.148.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.148.0)
* [OpenTelemetry Contrib - v0.148.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.148.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.71.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.71.0)
* [Python - v0.60b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.60b1)
* [Go - v0.23.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.23.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.147.0

### 🛑 Breaking changes 🛑

- `apis/v1beta1`: Move webhooks from the apis/v1beta1 package to the internal package internal/webhook (#4846)
- `v1alpha1`: Move webhooks from the apis/v1alpha1 package to the internal package internal/webhook (#4837)

### 🧰 Bug fixes 🧰

- `target allocator`: Fix Service Monitor/Pod Monitor in TargetAllocator doesnt pick up updates to secrets (#4091)
  Fixes issue where service/pod Monitors don't pick up updates to secrets.
  

### Components

* [OpenTelemetry Collector - v0.147.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.147.0)
* [OpenTelemetry Contrib - v0.147.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.147.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.71.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.71.0)
* [Python - v0.60b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.60b1)
* [Go - v0.23.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.23.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.146.0

### 💡 Enhancements 💡

- `target allocator`: Expose missing Prometheus CR fields in the Operator API (#1934)
  Added `podMonitorNamespaceSelector`, `serviceMonitorNamespaceSelector`, `scrapeConfigNamespaceSelector`,
  `probeNamespaceSelector`, `evaluationInterval`, and `scrapeProtocols` to the `prometheusCR`
  configuration within the `TargetAllocator` and `OpenTelemetryCollector`
  APIs to achieve feature parity with the underlying Target Allocator.
  
- `collector`: Add the hostUsers field to OpenTelemetryCommonFields to enable toggling support for isolating pod processes under a separate user namespace (#4366)
- `auto-instrumentation`: Add support for initContainers to instrumentation injector (#3308)
  Add support for instrumenting init containers.
  Init container support is available for Java, Python, Node.js, .NET and SDK-only, and works using the same annotation as for regular containers.
  
- `operator, collector`: Allow operator to get TLS settings from OpenShift `APIServer` CR and configure operands TLS settings. (#4669)
  Added operator flag `--tls-cluster-profile` which obtains the TLS min version and cipher suites from the OpenShift `APIServer` `cluster` custom resource (CR).
  It overrides the `--tls-min-version` and `--tls-cipher-suites` flags if set.
  The flags is disabled by default on Kubernetes and enabled on OpenShift.
  
  Added operator flag `--tls-configure-operands` which configures operands TLS settings (min version, cipher suites)
  based on the supplied operator TLS flags (`--tls-cipher-suites` and `--tls-min-version`) or from the OpenShift `APIServer` CR
  if `--tls-cluster-profile` is enabled.
  The flag is disabled by default on Kubernetes and enabled on OpenShift.
  
  The `--tls-min-version` defaults to `TLSv1.2` which matches the collector's default.
  The `--tls-cipher-suites` is empty by default which matches the collector's default.
  Therefore enabling `--tls-configure-operands` with the default TLS flags should not change the collector's behavior.
  
- `operator`: Add webhook server readiness check to the operator's /readyz endpoint so the pod is not marked ready before the webhook server is listening. (#3772)
  Previously the readiness probe used only healthz.Ping, causing a race where CRs 
  created right after deployment could hit "connection refused" from the webhook.
  Now the readyz endpoint includes a check using controller-runtime's
  StartedChecker which verifies the webhook TLS listener is actually accepting connections.
  

### 🧰 Bug fixes 🧰

- `collector`: Remove legacy finalizer from OpenTelemetryCollector CR when RBAC not available. (#4769)
  Finalizer usage was restricted to cluster scoped resources only. Legacy finalizer added by OpenTelemetry Operator
  <= v0.141.0 still blocks namespace deletion if the operator is removed first. The change removes finalizer with
  cluster-level RBAC availability.
  

### Components

* [OpenTelemetry Collector - v0.145.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.145.0)
* [OpenTelemetry Contrib - v0.145.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.145.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.71.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.71.0)
* [Python - v0.60b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.60b1)
* [Go - v0.23.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.23.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.145.0

### 🛑 Breaking changes 🛑

- `collector`: Remove operator.collector.default.config feature gate (#4473)

### 🚀 New components 🚀

- `clusterObservability`: Inital implementation of ClusterObservability CRD (#3820)
  This change provides an initial implementation of the Cluster Observability CRD and operator control loop.
  Reconcilation is disabled by default.
  Currently, the CRD is **not** included in the operator bundle and must be installed manually.
  To enable reconciliation, enable the `--feature-gates=+operator.clusterobservability` feature gate.
  

### 💡 Enhancements 💡

- `target allocator`: Add readiness and liveness probe configurations for target allocator CRD (#4639)
- `target allocator`: Make the least-weighted target allocation strategy take job name into account. (#3128)
  Uses job name instead of "first match" to when number of targets is equal. The effect is to spread out targets with the same job name across collectors.

### 🧰 Bug fixes 🧰

- `target allocator`: Fix TLS certificate hot-reload for mTLS connections (#4368)
  The Target Allocator now automatically reloads TLS certificates when they are renewed
  by cert-manager. Previously, certificate renewals required a pod restart because
  certificates were only loaded once at startup. The fix uses fsnotify to watch the
  certificate directory and dynamically reloads certificates via the GetCertificate
  callback, enabling seamless certificate rotation without downtime.
  
- `collector`: Configure collector to reload client certificate periodically (#4657)
  When the collector connects to the target allocator over mTLS, certificates were not automatically reloaded after expiration. This adds reload_interval to the TLS configuration, enabling the Prometheus receiver to periodically reload certificates from disk.
  
  The default interval of 5 minutes provides a good balance between picking up renewed certificates promptly and avoiding unnecessary overhead.
  
- `operator`: Set Kubernetes API server egress network policy port dynamically. (#4411)
  The operator network policy egress rule for the Kubernetes API server was hardcoded to port 6443.
  This PR uses uses `endpointslices.discovery.k8s.io -n default kubernetes` to get the port and IP addresses of the Kubernetes API server
  for the operator egress network policy.
  

### Components

* [OpenTelemetry Collector - v0.145.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.145.0)
* [OpenTelemetry Contrib - v0.145.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.145.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.70.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.70.0)
* [Python - v0.60b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.60b1)
* [Go - v0.23.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.23.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.144.0

### 💡 Enhancements 💡

- `operator`: change operator args in bundle to env variables (#4612)
  The default configuration in the OLM bundle has been changed from command-line arguments to environment variables,
  making it easily overwritable when deployed using OLM's Subscription config. Command-line flags continue to work.
  All Config struct fields now support environment variable configuration.
  
  Configuration set via the Subscription's config section will persist and be reapplied after operator upgrades.
  
  Example of overriding configuration via OLM Subscription:
  
  ```yaml
  apiVersion: operators.coreos.com/v1alpha1
  kind: Subscription
  metadata:
    name: opentelemetry-operator
  spec:
    channel: stable
    name: opentelemetry-operator
    source: operatorhubio-catalog
    sourceNamespace: olm
    config:
      env:
      - name: FEATURE_GATES
        value: "operator.networkpolicy,operand.networkpolicy"
      - name: ENABLE_GO_AUTO_INSTRUMENTATION
        value: "true"
      - name: METRICS_SECURE
        value: "false"
  ```
  

### 🧰 Bug fixes 🧰

- `collector`: Fix PodDisruptionBudget using all labels instead of selector labels, preventing PDB breakage during rollouts (#4623)
  Use stable selector labels instead of all CR labels to prevent PDB breakage when mutable labels change during rollouts.
- `auto-instrumentation`: Fix NGINX and Apache instrumentation init container creation to avoid copying init-container-incompatible fields. (#3729)
  The NGINX and Apache instrumentation init containers are now created from scratch instead of 
  cloning the main container, preventing probes, lifecycle hooks, and resize policies from being 
  applied to init containers.

### Components

* [OpenTelemetry Collector - v0.144.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.144.0)
* [OpenTelemetry Contrib - v0.144.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.144.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.69.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.69.0)
* [Python - v0.60b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.60b1)
* [Go - v0.23.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.23.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.143.0

### 🧰 Bug fixes 🧰

- `operator`: Fix operator ServiceMonitor not created on OpenShift (#4603)
  Two issues prevented the operator ServiceMonitor from being created on OpenShift:
  1. The OpenShift kustomize patches were incorrectly overwriting operator args, removing flags like `--create-sm-operator-metrics=true`.
  2. The prometheus-operator library `SchemeHTTPS` constant uses uppercase "HTTPS" which is rejected by ServiceMonitor CRD validation.
  

### Components

* [OpenTelemetry Collector - v0.143.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.143.0)
* [OpenTelemetry Contrib - v0.143.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.143.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.67.3](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.67.3)
* [Python - v0.60b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.60b1)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.142.0

### 🛑 Breaking changes 🛑

- `operator`: Remove kube-rbac-proxy from operator deployment and use controller-runtime built-in auth (#3369)
  The operator now uses controller-runtime built-in auth for the metrics server. It is disabled by default.
  The client accessing the metrics endpoint must have the following RBAC rule `nonResourceURLs: "/metrics", verbs: get`.
  Which didn't change from the previous approach of using kube-rbac-proxy.
  
  This changes adds following flags to the operator:
  `metrics-secure` - enables authentication and authorization for the metrics server. If no TLS certificates are provided, self signed certificates will be generated.
  `metrics-tls-cert-file` - TLS certificate file for the metrics server
  `metrics-tls-key-file` - TLS private key file for the metrics server
  
  This change changes the following flags on the operator:
  `--metrics-addr` - changes from `127.0.0.1:8080` to `:8443` which matches the operator's metrics service port.

### 💡 Enhancements 💡

- `target allocator`: Add support for prometheus scrape classes (#3600)
  Added support for configuring `scrapeClasses` when using the PrometheusCR-feature of the target allocator. The format of the `scrapeClasses` array is exactly as same as `spec.scrapeClasses` of the `Prometheus` CRD.
- `operator`: Add support for Kubernetes 1.35 (#4575)
- `collector`: exposes the `spec.hostPID` field for the collector. (#4214)
  This will allow to set the spec.HostPID field for the collector. By default this the field is false.

### 🧰 Bug fixes 🧰

- `target allocator`: Fix CA certificate race condition with client cert renewals by extending its duration and and renewal attempt. (#4441)
  The CA certificate now has a 2-year duration (instead of the default 90 days) to prevent race conditions
  where client and server certificates could be signed by different CA versions during simultaneous renewal.
  This ensures the CA remains stable while dependent certificates renew regularly.
  
- `collector`: Add finalizers to OpenTelemetryCollector CR only when cluster roles and bindings for SA are created by Operator. (#4367)
  Finalizer usage was restricted to cluster scoped resources only. Namespaced resources no longer receive finalizers,
  preventing blocked namespace deletion if the operator is removed first. The change aligns finalizer behavior with
  cluster-level RBAC availability, ensuring finalizers are applied only when the operator has the required
  cluster scoped permissions.
  
- `config`: Fix manager logger initialization (#4584)
  Apply config before setting up logger to configure it properly.
  
- `operator`: Fix the --annotations-filter and --labels-filter CLI flags. (#4594)

### Components

* [OpenTelemetry Collector - v0.142.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.142.0)
* [OpenTelemetry Contrib - v0.142.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.142.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.67.3](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.67.3)
* [Python - v0.60b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.60b1)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.141.0

### 💡 Enhancements 💡

- `collector`: Ensure the collector container is always listed first in the podspec (#4548)
  This is so tools like kubectx logs will always default to the collector container instead of any additional containers that are configured.
- `target allocator`: make evaluation_interval configurable for Prometheus CR watcher (#4520)
- `operator`: Support for Kubernetes `1.34` version. (#4415)

### Components

* [OpenTelemetry Collector - v0.141.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.141.0)
* [OpenTelemetry Contrib - v0.141.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.141.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.67.2](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.67.2)
* [Python - v0.60b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.60b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.140.0

### 🛑 Breaking changes 🛑

- `operator`: Remove native sidecar feature gate (#4451)
  The feature gate `operator.sidecarcontainers.native` has been removed.
  It was introduced in v0.111.0, enabled by default since v0.132.0, and marked as stable in v0.139.0.
  Native sidecars are now automatically enabled on Kubernetes v1.29+ without requiring a feature gate.
  If you were explicitly enabling or disabling this feature gate with `--feature-gates=+operator.sidecarcontainers.native`,
  you must remove that flag.
  

### 💡 Enhancements 💡

- `collector`: Promote the `operator.golang.flags` feature flag to Beta (#4452)
  The operator will set the GOMEMLIMIT and GOMAXPROCS environment variables based
  on the pod configuration of the collector container by default.
  
- `operator`: Use pod and namespace label selector in operator NetworkPolicy for the API server Egress on OpenShift. (#4490)
  On OpenShift use pod (`"apiserver": "true"`) and namespace (`kubernetes.io/metadata.name": "openshift-kube-apiserver"`)
  label selectors in API server Egress network policy.
  

### 🧰 Bug fixes 🧰

- `auto-instrumentation`: Fixes the precedence of `spec.env` in Instrumentation CR so global env vars correctly override defaults. (#4068)
  Previously, environment variables set under `spec.env` were ignored in favor of default instrumentation config, 
  unless duplicated in each language block. This change ensures the correct order of precedence is applied:
  language-specific env vars > spec.env > defaults.
  
- `collector`: Fix mounting spec.configmaps in sidecar mode (#4489)
  Configmaps defined in `spec.configmaps` were not properly mounted in the sidecar mode.
  
- `github action`: Remove unused VERSION and VERSION_DATE environment variables from publish workflows (#4470)
  Removed the unused "Read version" step that set VERSION and VERSION_DATE environment variables in both publish-target-allocator.yaml and publish-operator-opamp-bridge.yaml workflows. These variables were never referenced anywhere in the workflows.
  

### Components

* [OpenTelemetry Collector - v0.140.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.140.0)
* [OpenTelemetry Contrib - v0.140.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.140.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.66.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.66.0)
* [Python - v0.59b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.59b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.139.0

### 💡 Enhancements 💡

- `operator`: Promote the `operator.sidecarcontainers.native` feature flag to Stable. (#4451)
  By default, the operator will continue to use native sidecars on Kubernetes versions
  newer than 1.29. This behaviour cannot be disabled.
  The operator flag will be removed with the release of version `0.140.0`.
  
- `collector`: Promote the `operator.collector.default.config` feature gate to Stable (#4453)

### Components

* [OpenTelemetry Collector - v0.139.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.139.0)
* [OpenTelemetry Contrib - v0.139.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.139.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.66.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.66.0)
* [Python - v0.59b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.59b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.138.0


### 💡 Enhancements 💡

- `collector`: Migrate simple OpenTelemetryCollector validations from the webhook to CRD annotations so Kubernetes enforces them server-side. ()

### 🛑 Breaking changes 🛑

- `target allocator`: Remove the operator.collector.targetallocatorcr feature flag (#2422)
  This behavior has been enabled by default since version 0.127.0.

### 🚩 Deprecations 🚩

- `auto-instrumentation`: Deprecate VolumeSizeLimit in the Instrumentation CRD (#3382)
  - The `volumeSizeLimit` field is deprecated.
  - Use `spec.<lang>.volume.size` instead of `spec.<lang>.volumeSizeLimit`.
  - The validating webhook emits a warning when `volumeSizeLimit` is used.

### 🧰 Bug fixes 🧰

- `target allocator`: Add missing TA ownership watches to cert-manager Certificate and Issuer (#4368)
- `collector`: Set the log level to 4 when default pdb is created. ()
- `collector`: Fix autoscaler not scaling above minReplicas; replicas now respect the scale subresource and never fall below autoscaler.minReplicas. (#4400) Also rename helper `GetInitialReplicas` to `GetDesiredReplicas` to reflect reconcile-time behavior.


### Components

* [OpenTelemetry Collector - v0.138.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.138.0)
* [OpenTelemetry Contrib - v0.138.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.138.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.64.1](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.64.1)
* [Python - v0.59b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.59b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.137.0

### 🛑 Breaking changes 🛑

- `target allocator`: Promote the operator.collector.targetallocatorcr feature flag to Stable (#2422)
  The flag can no longer be disabled. It will be completely removed in 0.138.0.

### 💡 Enhancements 💡

- `collector`: Add logs when the Operator finds an issue during the unmarshall process for spec.service.telemetry section. (#4111)
- `collector`: Add spec.dnsPolicy field to the OpenTelemetryCollector to allow users to specify the DNS policy for the collector pods. (#4265)
- `github action`: Add link checking workflow to validate documentation (#3425)
  - Added ci-markdown-link.yml workflow using linkspector to check for broken links in markdown files
  - Added .linkspector.yml configuration file
- `collector`: add startup probe to the collector CRD (#4347)
- `collector`: Validate collector ports from the config to ensure they are within the valid range (1-65535). (#4399)
  - This change adds validation for collector ports specified in the configuration file.
  - Ports must be within the range of 1 to 65535; otherwise, an error will be raised during CR creation.
  - This helps prevent misconfigurations that could lead to runtime errors.


### 🧰 Bug fixes 🧰

- `collector`: Respect telemetry metrics readers when deriving the internal metrics endpoint. (#4049, #4233)
  - Fixes monitoring Service and container port mismatches when `.spec.config.service.telemetry.metrics.readers[].pull.exporter.prometheus.port` is set.
  - Defaults remain `0.0.0.0:8888` when neither address nor a Prometheus reader is configured.

- `target allocator, opamp`: Fix version not being updated after version upgrade. (#4378)
- `target-allocator`: Fixed potential duplicate scrape targets caused by Prometheus relabeling. (#3617)
- `auto-instrumentation`: Fix nginxCloneScriptTemplate for old shells (#3651)

### Components

* [OpenTelemetry Collector - v0.137.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.137.0)
* [OpenTelemetry Contrib - v0.137.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.137.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.64.1](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.64.1)
* [Python - v0.59b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.59b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.136.0

### 🧰 Bug fixes 🧰

- `target-allocator`: Fixes the incorrect k8s version for the traffic distribution feature. (#4394)
- `collector`: Fix statefulset serviceName field change handling. (#4371)
  The Operator 0.129.1 introduced a new feature which allows setting the serviceName of the collector statefulset ([#4041](https://github.com/open-telemetry/opentelemetry-operator/pull/4041)).
  This feature introduced two issues:
  1. upgrade failure because the default stateful serviceName changed
  2. the statefulset serviceName field is mutable, therefore a change of the collector serviceName field is not applied


### Components

* [OpenTelemetry Collector - v0.136.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.136.0)
* [OpenTelemetry Contrib - v0.136.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.136.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.64.1](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.64.1)
* [Python - v0.58b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.58b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.135.0

### 💡 Enhancements 💡

- `collector, target allocator`: Add TrafficDistribution support for OpenTelemetryCollector and TargetAllocator Services (#4285)
  The TrafficDistribution field is now available in OpenTelemetryCollector and TargetAllocator.
  This field allows setting the traffic distribution policy for Kubernetes Services.


### Components

* [OpenTelemetry Collector - v0.135.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.135.0)
* [OpenTelemetry Contrib - v0.135.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.135.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.63.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.63.0)
* [Python - v0.58b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.58b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.134.0

### 💡 Enhancements 💡

- `target allocator`: Add CollectorTargetReloadInterval option to configure the interval at which the Prometheus receiver reloads targets from the target allocator (#4095)

### 🧰 Bug fixes 🧰

- `collector`: Always return a valid OpenTelemetryCollector configuration during v1beta1 conversion. (#4288)

### Components

* [OpenTelemetry Collector - v0.134.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.134.0)
* [OpenTelemetry Contrib - v0.134.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.134.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.63.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.63.0)
* [Python - v0.58b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.58b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.133.0

### ⚠️ Skip Release ⚠️

  - `operator`: Skipped OpenTelemetry Operator release due to an issue on the collectors protobuf parsing that caused HTTP 400 errors for metric submissions. In case of expecitly using the collector v0.133.0 this behavior can be by passed by disabling the collector feature gate `pdata.useCustomProtoEncoding`.
  For more details see: [opentelemetry-collector#13727](https://github.com/open-telemetry/opentelemetry-collector/issues/13727)

  ```yaml
  apiVersion: opentelemetry.io/v1beta1
  kind: OpenTelemetryCollector
  metadata:
    name: my-collector
  spec:
    image: otel/opentelemetry-collector:0.133.0
    args:
      - --feature-gates=-pdata.useCustomProtoEncoding
  ```

## 0.132.0

### 🚩 Deprecations 🚩

- `collector`: Remove opencensus receiver from parsing logic as it is no longer supported in OpenTelemetry Collector (#4239)
  The opencensus receiver has been removed from the operator's receiver parsing logic.
  Since 2025-02-14 its no longer supported and got removed from the [Collector Distributions](https://github.com/open-telemetry/opentelemetry-collector-releases/pull/1056#pullrequestreview-3079408414).


### 💡 Enhancements 💡

- `collector`: enable native sidecar on OpenShift 4.16+ with k8s version newer then v1.29 by default. (#4247)
- `collector`: Use native sidecar on k8s 1.29+ (#3356)
  The operator will automatically use native sidecars whenever a Kubernetes
  version 1.29 or higher is discovered.
  The usage of native sidecars can be disabled with `--feature-gates=-sidecarcontainers.native`.
  See: https://kubernetes.io/blog/2023/08/25/native-sidecar-containers/

- `collector`: Add network policy for the collector. (#4231)
  This change adds a network policy to the collector to allow traffic to all collector receivers and egress traffic from the collector pod.
  The collector network policy can be enabled in the collector CR.
  ```yaml
  spec:
    networkPolicy:
      enabled: true
  ```
  By default it is disabled, however the default value is configured with a feature gate `--feature-gates=operand.networkpolicy`.
  The feature gate will be enabled in the future releases.

- `operator`: Operator now creates a NetworkPolicy to restrict access to the operator pod. (#4230)
  The operator network policy can be enabled with `--feature-gates=+operator.networkpolicy`.
  The feature gate is disabled by default and it will be enabled in the future releases.
  Following APIs are allowe: ingress on port 9443 (webhook), 8080 (metrics port), 8443 (metrics RBAC proxy) and egress on port 6443 (API server).

- `target allocator`: Add network policy for the target allocator. (#4231)
  This change adds a network policy to the target allocator which allows traffic to the port `8080` and outgoing traffic to the API server.
  The target allocator network policy can be enabled in the target allocator CR.
  ```yaml
  spec:
    networkPolicy:
      enabled: true
  ```
  By default it is disabled, however the default value is configured with a feature gate `--feature-gates=operand.networkpolicy`.
  The feature gate will be enabled in the future releases.

- `opamp`: Correlates the OpAMP data from the proxy server with the bridge's own OpAMP data. (#3837)
- `collector`: k8sattributes: Add automatic RBAC for new service.name resource attribute generator (#4131)
  The k8sattributes processor recently added support for automatic service.name resource attribute generation.
  This change ensures that when service.name is configured in the k8sattributes processor, the operator
  automatically adds the necessary RBAC rules for replicasets access, which is required for extracting
  k8s.deployment.name.

### 🧰 Bug fixes 🧰

- `opamp`: fixes a bug where the bridge deployment wouldn't rollout on a config change. (#4020)
- `collector`: Fix a Deployment restart issue caused when the HPA settings changed, the webhook would modify spec.replicas. (#2585)
- `collector`: Operator no longer overwrites ingress annoations on change (#4322)
  The operator now respects external manipulations of the Ingress object — instead of
  overwriting annotations it respects existing to prevent annotation-overwrite issues
  that caused reconciliation loops with external controllers (e.g., Rancher).

- `collector, target allocator, opamp`: Remove unnecessary cert-manager CA annotation from CRDs (#4321)
  Remove annotation `cert-manager.io/inject-ca-from` from all OpenShift CRD manifests. The CRDs on OpenShift are installed via OLM which handles the CA injection.
  The annotation is also not needed for non-OpenShift installations on CRDs that do not have a conversion webhook.

### Components

* [OpenTelemetry Collector - v0.132.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.132.0)
* [OpenTelemetry Contrib - v0.132.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.132.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.62.2](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.62.2)
* [Python - v0.57b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.57b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.131.0

### 🛑 Breaking changes 🛑

- `operator`: Drop support for Kubernetes 1.23 and 1.24 (#4104)

### 💡 Enhancements 💡

- `collector`: Add support for extraLabels in ServiceMonitor creation (#4138)
  Added extraLabels field to MetricsConfigSpec in v1beta1 API to allow custom labels on ServiceMonitor resources.
  This enables users to add additional labels to ServiceMonitors created by the operator for better organization and filtering.

- `manager, target-allocator, opamp-bridge, must-gather`: add -trimpath when building binaries (#4078)
- `collector, targer allocator,  opamp`: Require Go 1.24+ to build the collector, target allocator, and opamp. (#4173)
- `collector`: Added RBAC permissions for config.extensions.k8s_observer. (#4113)
  Generating RBAC rules for the k8s_observer extension in the OpenTelemetry Collector when used in the operator.
  The change addresses the issue where the collector lacked necessary permissions to list and watch Kubernetes resources.

- `auto-instrumentation`: Upgrade urllib3 upper limit following Python 3.8 support drop (#3712)

### 🧰 Bug fixes 🧰

- `collector`: added check for maxReplica when minReplica is set in autoscaler (#4160)
  When using the AutoScaler, maxReplica must be set when minReplica is set.
- `target allocator`: check CRD availability before registering informers (#3987)
- `target allocator`: Allow collector to use TLS Config from Target Allocator with ScrapeConfig (#3724)
  This change allows the target allocator to configure TLS Config for a collector using the ScrapeConfig.


### Components

* [OpenTelemetry Collector - v0.131.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.131.1)
* [OpenTelemetry Contrib - v0.131.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.131.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.62.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.62.0)
* [Python - v0.57b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.57b0)
* [Go - v0.22.1](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.22.1)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.129.1

### 🛑 Breaking changes 🛑

- `pkg/instrumentation`: Move pkg/instrumentation to internal/instrumentation (#4140)
- `targetallocator, collector`: Remove stable feature gate PrometheusOperatorIsAvailable (#4141)

### 💡 Enhancements 💡

- `controller`: Harmonize CLI and env var configuration to allow setting all configuration (#3565)
  In order of priority, the default configuration is assigned first, overwritten by environment variables and CLI arguments successively.

- `managementState`: managementState property on resources is no longer a required field since it has a default value as managed (#4076)
- `operator`: Support for Kubernetes `1.33`  version. (#4048)
- `target allocator`: Adds support for HTML output in the target allocator. (#3622)
- `controller`: Support a yaml config file to set all the configuration options exposed by controllers (#3565)

### 🧰 Bug fixes 🧰

- `target allocator`: ensure stable iteration order of target labels when generating hash (#4082)
- `target allocator`: Fix OpenShift must-gather for Target Allocator (#4084)
- `opampbridge`: Do not register the opampbridge webhook if the CRD is not present (#4070)
- `auto-instrumentation`: Fix the bug that k8s.container.name in OTEL_RESOURCE_ATTRIBUTES env is not set correctly for Go the auto-instrumentation when the pod has multiple containers. (#4089)
- `collector`: Fix the headless service name in StatefulSet mode to ensure consistent DNS resolution. The ServiceName field in the OpenTelemetryCollector spec can be used to customize the StatefulSet's serviceName. (#4029)
  The ServiceName field in the OpenTelemetryCollector
  spec can be used to customize the StatefulSet's serviceName if needed, while maintaining
  the default behavior of using the headless service name.
- `operator`: Remove invalid `operator.observability.prometheus` feature flag references (#4159)
  Fixed operator installation failure caused by references to the non-existent `operator.observability.prometheus` feature flag.
  Removed the flag from the bundle and cleaned up API and documentation references.

### Components

* [OpenTelemetry Collector - v0.129.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.129.0)
* [OpenTelemetry Contrib - v0.129.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.129.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.58.1](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.58.1)
* [Python - v0.54b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.54b1)
* [Go - v0.21.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.21.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.127.0

### 💡 Enhancements 💡

- `collector`: Move validation to be part of the CRD for sidecar mode (#3319)
- `target allocator`: Promote the operator.collector.targetallocatorcr feature flag to Beta (#2422)

  As a result of this change, when the target allocator section is enabled in the Collector CR,
  this now creates a TargetAllocator CR instead of generating the manifests directly. Behavior should otherwise be
  unchanged. You can go back to the previous behaviour by passing the
  `--feature-gates=-operator.collector.targetallocatorcr` command-line option to the operator.

- `collector`: Set the default spec.replicas to 1 in the OpenTelemetryCollector CRD. (#4042)

  This default no longer relies on the admission webhook.


### 🧰 Bug fixes 🧰

- `collector, target allocator`: Fix operator RBAC for managing targetallocator finalizers on OpenShift. (#4069)
  On OpenShift `OwnerReferencesPermissionEnforcement` is enabled by default, which requires the operator to have permissions to remove finalizers from resources it owns.
  https://kubernetes.io/docs/reference/access-authn-authz/admission-controllers/#ownerreferencespermissionenforcement

- `target allocator`: Add app.kubernetes.io/managed-by label to Target Allocator CRs created by the Collector CR (#4025)
- `target allocator`: Fixes an issue where the same target from two different jobs was being allocated for only one job (#4044)

### Components

* [OpenTelemetry Collector - v0.127.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.127.0)
* [OpenTelemetry Contrib - v0.127.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.127.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.58.1](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.58.1)
* [Python - v0.54b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.54b1)
* [Go - v0.21.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.21.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.126.0

### 🛑 Breaking changes 🛑

- `target-allocator`: Switch to Prometheus 3.0 defaults for ScraperProtocols, requires prometheusreceiver >0.120.0 (#3872)

### 💡 Enhancements 💡

- `target-allocator`: Allow to configure ScraperProtocols in prometheus common config (#4000)
- `target allocator`: set default target allocator grace period to 30 seconds (#3989)
  The config option collectorNotReadyGracePeriod have been set to 30s by default. The target allocator now waits for 30 seconds before reallocating targets from a collector which isn't Ready.
  Setting this value to 0 will restore previous behaviour.

### 🧰 Bug fixes 🧰

- `otel-allocator`: Remove overwrite of global config ScraperProtocols (#3996)
- `target allocator`: Fix user-defined volumes in the TargetAllocator CR (#3992)
- `collector`: add terminationGracePeriodSeconds to DaemonSet and StatefulSet specs (#4003)

### Components

* [OpenTelemetry Collector - v0.126.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.126.0)
* [OpenTelemetry Contrib - v0.126.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.126.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.58.1](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.58.1)
* [Python - v0.54b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.54b1)
* [Go - v0.21.0](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.21.0)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.125.0

### 💡 Enhancements 💡

- `webhook`: Allow to run the operator without the OpenTelemetry CRDs present (#3568)
  Skip registering the webhook and keep the operator working in case the OpenTelemetryCollector CRDs are not deployed.


### 🧰 Bug fixes 🧰

- `collector`: Fixes container port duplication for user-provided and operator inferred ports (#3950)
  This patch improves container port collisions when the user defines additional ports in the CR.

  When ports are specified in the CR:
  - If a port number from the CR matches a port inferred from the config, the inferred port is removed
  - If a port name from the CR matches an inferred port name, the inferred port is renamed to "port-{number}"

- `collector`: Prevent the operator from overriding the env vars defined by the user in the OpenTelemetryCollector spec. (#3963)
  This change ensures that the operator does not override the environment variables defined by the user in the OpenTelemetryCollector spec.
  It combines user-defined environment variables with automatically inferred ones, giving precedence to user-defined ones.

- `opamp`: Fix config loading priority (#3928)
- `target allocator`: Fix config loading priority (#3928)
- `collector`: Set the `statusReplicas` field for the `DaemonSet` (#3930)
- `collector`: Fix OpenShift internal collector metrics dashboards to use `_total` suffix (#3994)
  The following settings (or missing metrics configuration since 0.119.0) exposes metrics with `_total` suffix:
  ```yaml
     service:
       telemetry:
         metrics:
           readers:
            - pull:
              exporter:
                prometheus:
                  host: '0.0.0.0'
                  port: 8888
  ```

  The following settings exposes metrics without `_total` suffix:
  ```yaml
     service:
       telemetry:
           address: 0.0.0.0:8888
  ````

- `targetallocator`: Do not override the collector namespace from the config file if the environment variable is not set. (#3976)

### Components

* [OpenTelemetry Collector - v0.125.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.125.0)
* [OpenTelemetry Contrib - v0.125.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.125.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.58.1](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.58.1)
* [Python - v0.53b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.53b1)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.124.0

### 💡 Enhancements 💡

- `collector`: Re-try failed upgrades (#3515)
  The upgrade process runs now in the reconcile loop.
  In case of an error, the operator re-tries the upgrade with exponential backoff.


### Components

* [OpenTelemetry Collector - v0.124.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.124.0)
* [OpenTelemetry Contrib - v0.124.1](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.124.1)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.58.0](https://github.com/open-telemetry/opentelemetry-js-contrib/releases/tag/auto-instrumentations-node-v0.58.0)
* [Python - v0.53b1](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.53b1)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.123.0

### 💡 Enhancements 💡

- `opamp`: Enables the OpAMP Bridge to act as a read-only proxy for effective configuration and health reporting. (#3823)

### 🧰 Bug fixes 🧰

- `collector`: Fix the telemetry config to not override the user-defined config. (#3913)
- `collector`: Fix Jaeger query extension default endpoint (#3906)
  The operator 0.122.0 introduced a fix to add a default endpoint. However, for Jaeger query extension the endpoint
  was put in the wrong place, causing collector to fail to start due to an incorrect config.


### Components

* [OpenTelemetry Collector - v0.123.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.123.1)
* [OpenTelemetry Contrib - v0.123.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.123.1)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.57.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.57.1)
* [Python - v0.51b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.51b0)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.122.0

### 🛑 Breaking changes 🛑

- `auto-instrumentation`: Update recommended resource attributes to match the [semantic conventions](https://github.com/open-telemetry/semantic-conventions/blob/main/docs/non-normative/k8s-attributes.md) (#3797)
  This change updates the recommended resource attributes to match the [semantic conventions](https://github.com/open-telemetry/semantic-conventions/blob/main/docs/non-normative/k8s-attributes.md).
  The following attributes have been updated:
  - `service.version` now uses the docker image digest in addition to the tag
  - the well-known label `app.kubernetes.io/part-of` for `service.namespace` has been removed
  - the well-known label `app.kubernetes.io/instance` has been added (translates to `service.name`)
  - `service.namespace` now also uses the Kubernetes namespace name (if `resource.opentelemetry.io/service.namespace` is not set)

  **You can do the following to avoid breaking changes**:
  - `service.version`: Set the version explicitly using `resource.opentelemetry.io/service.version`
    (not recommended, the version has only been made more specific)
  - `service.namespace`: Set the namespace explicitly using `resource.opentelemetry.io/service.namespace` -
    or just rely on the Kubernetes namespace name, which is now the default
  - `service.name`: If you have enabled `useLabelsForResourceAttributes`:
    Set the name explicitly using `resource.opentelemetry.io/service.name` if `app.kubernetes.io/instance` is used for another purpose


### 💡 Enhancements 💡

- `target allocator`: Specific changes on CRD, Manifest, Controller, etc to allow specifying value for collector grace period (#3781)
- `auto-instrumentation`: Increase default instrumentation memory limit to 256Mi (#3479)

### 🧰 Bug fixes 🧰

- `collector`: Fix the default configuration for the internal metrics endpoint (#3730)
- `collector`: Set the default endpoint to 0.0.0.0:13133 for the collector health check extension (#3825, #3688)

### Components

* [OpenTelemetry Collector - v0.122.1](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.122.1)
* [OpenTelemetry Contrib - v0.122.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.122.1)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.56.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.56.0)
* [Python - v0.51b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.51b0)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.121.0

### 🛑 Breaking changes 🛑

- `all`: Move feature gate `operator.observability.prometheus` to stable (#3669)
- `operator`: Remove the deprecated `--label` command-line option (#3236)
  Use `--labels-filter` instead.

### 💡 Enhancements 💡

- `opamp`: Allows specifying non-identifying attributes for the Bridge, also follows OpAMP guidelines for reporting instance.service.id (#2301)
- `target allocator`: Allow setting the collector namespace via the config file (#3782)
- `auto-instrumentation`: Add support to set image pull policy for agent images (#3575)
- `auto-instrumentation`: Enhanced Java auto-instrumentation with improved volume mount paths and configuration options (#3843)
  - Added support for unique volume mount paths for Java instrumentation
  - Improved configuration options for Java auto-instrumentation
  - Enhanced stability and reliability of Java instrumentation process
- `target allocator`: Add support for setting the allowNamespaces and denyNamespaces in the target allocator.
 (#3086)
  allowNamespaces can be set to an empty list to watch all namespaces (default) or to list of namespaces to watch.
  denyNamespaces can be set to an empty list to deny watching any namespaces (default) or to a list of namespaces to deny watching.

- `target allocator`: Do not assign targets to a collector pod that is not Ready for longer than a non-zero grace period (#3781)

### 🧰 Bug fixes 🧰

- `collector`: Add nil check for Extensions in GetLivenessProbe and GetReadinessProbe functions (#3747)

### Components

* [OpenTelemetry Collector - v0.121.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.121.0)
* [OpenTelemetry Contrib - v0.121.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.121.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.51b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.51b0)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.120.0
No changes.

### Components

* [OpenTelemetry Collector - v0.120.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.120.0)
* [OpenTelemetry Contrib - v0.120.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.120.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.51b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.51b0)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.119.0

### 🛑 Breaking changes 🛑

- `operator`: Make ServiceMonitor for operator metrics optional and disable it by default (#3474)
  Add `--create-sm-operator-metrics` flag to create a ServiceMonitor for the operator metrics.
  This is disabled by default, which is a breaking change, because it was enabled by default in 0.113.0 and 0.114.0.

### 🧰 Bug fixes 🧰

- `auto-instrumentation`: add upper version limit to Python dependency urllib3 (#3616)
- `target allocator`: check for Prometheus CRDs before watching Service/Pod Monitors (#3726)

### Components

* [OpenTelemetry Collector - v0.119.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.119.0)
* [OpenTelemetry Contrib - v0.119.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.119.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.51b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.51b0)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.118.0

### 🚀 New components 🚀

- `target allocator`: Introduce TargetAllocator CRD (#2422)
  See the [CRD changelog](./docs/reference/crd-changelog.md) for more information.

### 💡 Enhancements 💡

- `target allocator`: Support camelcase matchLabels and matchExpressions in target allocator config (#3350)

### 🧰 Bug fixes 🧰

- `collector`: Fix config handling with null values. (#3452)
  Fix the defaulting webhook error `src and dst must not be nil` caused by defaulting a known component with a null value:
  e.g.
  ```yaml
  receivers:
    zipkin:
  ```
- `collector`: Prevent mounting secrets to collector when TA is not deployed and mTLS feature gate is enabled (#3456)

### Components

* [OpenTelemetry Collector - v0.118.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.118.0)
* [OpenTelemetry Contrib - v0.118.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.118.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.50b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.50b0)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.117.0

### 🛑 Breaking changes 🛑

- `target allocator`: change metric `opentelemetry_allocator_targets_remaining` type from counter to gauge (#3578)

### 💡 Enhancements 💡

- `auto-instrumentation`: add Python instrumentation of aiokafka, click (#3611)
- `operator`: Add support for Kubernetes `1.32` (#3544)

### Components

* [OpenTelemetry Collector - v0.117.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.117.0)
* [OpenTelemetry Contrib - v0.117.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.117.0)
* [Java auto-instrumentation - v1.33.6](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.6)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.50b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.50b0)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.116.0

### 💡 Enhancements 💡

- `target allocator`: Process discovered targets asyncchronously (#1842)
  This change enables the target allocator to process discovered targets asynchronously.
  This is a significant performance improvement for the target allocator, as it allows it to process targets in parallel, rather than sequentially.
  This change also introduces new metrics to track the performance of the target allocator.
    - opentelemetry_allocator_process_targets_duration_seconds: The duration of the process targets operation.
    - opentelemetry_allocator_process_target_groups_duration_seconds: The duration of the process target groups operation.


### 🧰 Bug fixes 🧰

- `operator`: Fix the admission webhook to when metrics service address host uses env var expansion (#3513)
  This should allow the metrics service address to have the host portion expanded from an environment variable,
  like `$(env:POD_IP)` instead of using `0.0.0.0`, which is the [recommended by the Collector](https://github.com/open-telemetry/opentelemetry-collector/blob/main/docs/security-best-practices.md#safeguards-against-denial-of-service-attacks).

- `auto-instrumentation`: Apache instrumentation sidecar fails to start if target container define lifecycle (#3547)
- `collector`: Fix deletion of optional resources for OpenTelemetryCollector CRs (#3454)

### Components

* [OpenTelemetry Collector - v0.116.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.116.1)
* [OpenTelemetry Contrib - v0.116.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.116.1)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.50b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.50b0)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.1.0](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.1.0)
* [Nginx - 1.1.0](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.1.0)

## 0.115.0

### 💡 Enhancements 💡

- `collector`: enables support for pulling scrape config and probe CRDs in the target allocator (#1842)
- `collector`: support for creating a service for extensions when ports are specified. (#3460)

### 🧰 Bug fixes 🧰

- `github action`: Add new line character at the end of PrometheusRule file. (#3503)
- `auto-instrumentation`: Reverts PR 3379 which inadvertently broke users setting JAVA_TOOL_OPTIONS (#3463)
  Reverts a previous PR which was causing JAVA_TOOL_OPTIONS to not be overriden when
  set by users. This was resulting in application crashloopbackoffs for users relying
  on java autoinstrumentation.

- `auto-instrumentation`: Remove the mapping of `app.kubernetes.io/instance` to `service.instance.id` (#3495)
  Technically, this is a breaking change, but we regard it as a bug fix because the previous behavior was incorrect.

  if you did have multiple container instrumentation and use `app.kubernetes.io/instance` to set the `service.instance.id`,
  you will now see multiple instances in the UI - which is the correct behavior.

  You can still use the attribute `resource.opentelemetry.io/service.instance.id` to set the `service.instance.id`,
  which will be shared across all containers in the pod - but this is not recommended for multiple container instrumentation instances.

  Refer to the [semantic conventions](https://opentelemetry.io/docs/specs/semconv/resource/#service-experimental)
  for more information.


### Components

* [OpenTelemetry Collector - v0.115.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.115.1)
* [OpenTelemetry Contrib - v0.115.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.115.1)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.19.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.19.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.114.1

### 🧰 Bug fixes 🧰

- `auto-instrumentation`: Reverts PR 3379 which inadvertently broke users setting JAVA_TOOL_OPTIONS (#3463)
  Reverts a previous PR which was causing JAVA_TOOL_OPTIONS to not be overriden when
  set by users. This was resulting in application crashloopbackoffs for users relying
  on java autoinstrumentation.
- `github action`: Add new line character at the end of PrometheusRule file. (#3503)

### Components

* [OpenTelemetry Collector - v0.114.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.114.0)
* [OpenTelemetry Contrib - v0.114.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.114.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.17.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.17.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.114.0

### 💡 Enhancements 💡

- `collector`: Create RBAC rules for the k8s_cluster receiver automatically. (#3427)
- `collector`: Create RBAC rules for the k8sobjects receiver automatically. (#3429)
- `collector`: Add a warning message when one created collector needs extra RBAC permissions and the service account doesn't have them. (#3432)
- `target allocator`: Added allocation_fallback_strategy option as fallback strategy for per-node allocation strategy, can be enabled with feature flag operator.targetallocator.fallbackstrategy (#3477)

  If using per-node allocation strategy, targets that are not attached to a node will not
  be allocated. As the per-node strategy is required when running as a daemonset, it is
  not possible to assign some targets under a daemonset deployment.
  Feature flag operator.targetallocator.fallbackstrategy has been added and results in consistent-hashing
  being used as the fallback allocation strategy for "per-node" only at this time.

- `auto-instrumentation`: updated node auto-instrumentation dependencies to the latest version (#3476)

  - auto-instrumentations-node to 0.53.0
  - exporter-metrics-otlp-grpc to 0.55.0
  - exporter-prometheus to 0.55.0

- `operator`: Replace references to gcr.io/kubebuilder/kube-rbac-proxy with quay.io/brancz/kube-rbac-proxy (#3485)

### 🧰 Bug fixes 🧰

- `operator`: Operator pod crashed if the Service Monitor for the operator metrics was created before by another operator pod. (#3446)

  Operator fails when the pod is restarted and the Service Monitor for operator metrics was already created by another operator pod.
  To fix this, the operator now sets the owner reference on the Service Monitor to itself and checks if the Service Monitor already exists.

- `auto-instrumentation`: Bump base memory requirements for python and go (#3479)

### Components

* [OpenTelemetry Collector - v0.114.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.114.0)
* [OpenTelemetry Contrib - v0.114.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.114.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.17.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.17.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.113.1

This release fixes an important bug that caused the operator to crash when prometheus-operator CRDs were present in the cluster. See #3446 for details. This fix is also present in v0.114.0.

### 🧰 Bug fixes 🧰

- `operator`: Operator pod crashed if the Service Monitor for the operator metrics was created before by another operator pod. (#3446)
  Operator fails when the pod is restarted and the Service Monitor for operator metrics was already created by another operator pod.
  To fix this, the operator now sets the owner reference on the Service Monitor to itself and checks if the Service Monitor already exists.

### Components

* [OpenTelemetry Collector - v0.113.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.113.0)
* [OpenTelemetry Contrib - v0.113.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.113.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.17.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.17.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.113.0

### 💡 Enhancements 💡

- `operator`: Programmatically create the `ServiceMonitor` for the operator metrics endpoint, ensuring correct namespace handling and dynamic configuration. (#3370)
  Previously, the `ServiceMonitor` was created statically from a manifest file, causing failures when the
  operator was deployed in a non-default namespace. This enhancement ensures automatic adjustment of the
  `serverName` and seamless metrics scraping.
- `collector`: Create RBAC rules for the k8s_events receiver automatically. (#3420)
- `collector`: Inject environment K8S_NODE_NAME environment variable for the Kubelet Stats Receiver. (#2779)
- `auto-instrumentation`: add config for installing musl based auto-instrumentation for Python (#2264)
- `auto-instrumentation`: Support `http/json` and `http/protobuf` via OTEL_EXPORTER_OTLP_PROTOCOL environment variable in addition to default `grpc` for exporting traces (#3412)
- `target allocator`: enables support for pulling scrape config and probe CRDs in the target allocator (#1842)

### 🧰 Bug fixes 🧰

- `collector`: Fix mutation of deployments, statefulsets, and daemonsets allowing to remove fields on update (#2947)

### Components

* [OpenTelemetry Collector - v0.113.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.113.0)
* [OpenTelemetry Contrib - v0.113.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.113.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.17.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.17.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.112.0

### 💡 Enhancements 💡

- `auto-instrumentation`: Support configuring Java auto-instrumentation when runtime configuration is provided from configmap or secret. (#1814)
  This change allows users to configure JAVA_TOOL_OPTIONS in config map or secret when the name of the variable is defined in the pod spec.
  The operator in this case set another JAVA_TOOL_OPTIONS that references the original value
  e.g. `JAVA_TOOL_OPTIONS=$(JAVA_TOOL_OPTIONS) -javaagent:/otel-auto-instrumentation-java/javaagent.jar`.

- `auto-instrumentation`: Adds VolumeClaimTemplate field to Instrumentation spec to enable user-definable ephemeral volumes for auto-instrumentation. (#3267)
- `collector`: Add support for persistentVolumeClaimRetentionPolicy field (#3305)
- `auto-instrumentation`: build musl based auto-instrumentation in Python docker image (#2264)
- `auto-instrumentation`: An empty line should come before the addition of Include ...opentemetry_agent.conf, as a protection measure against cases of httpd.conf w/o a blank last line (#3401)
- `collector`: Add automatic RBAC creation for the `kubeletstats` receiver. (#3155)
- `auto-instrumentation`: Add Nodejs auto-instrumentation image builds for linux/s390x,linux/ppc64le. (#3322)

### 🧰 Bug fixes 🧰

- `target allocator`: Permission check fixed for the serviceaccount of the target allocator (#3380)
- `target allocator`: Change docker image to run as non-root (#3378)

### Components

* [OpenTelemetry Collector - v0.112.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.112.0)
* [OpenTelemetry Contrib - v0.112.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.112.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.15.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.15.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.111.0

### 💡 Enhancements 💡

- `auto-instrumentation`: set OTEL_LOGS_EXPORTER env var to otlp in python instrumentation (#3330)

- `collector`: Expose the Collector telemetry endpoint by default. (#3361)

  The collector v0.111.0 changes the default binding of the telemetry metrics endpoint from `0.0.0.0` to `localhost`.
  To avoid any disruption we fallback to `0.0.0.0:{PORT}` as default address.
  Details can be found here: [opentelemetry-collector#11251](https://github.com/open-telemetry/opentelemetry-collector/pull/11251)


- `auto-instrumentation`: Add support for specifying exporter TLS certificates in auto-instrumentation. (#3338)

  Now Instrumentation CR supports specifying TLS certificates for exporter:
  ```yaml
  spec:
    exporter:
      endpoint: https://otel-collector:4317
      tls:
        secretName: otel-tls-certs
        configMapName: otel-ca-bundle
        # otel-ca-bundle
        ca_file: ca.crt
        # present in otel-tls-certs
        cert_file: tls.crt
        # present in otel-tls-certs
        key_file: tls.key
  ```

  * Propagating secrets across namespaces can be done with https://github.com/EmberStack/kubernetes-reflector or https://github.com/zakkg3/ClusterSecret
  * Restarting workloads on certificate renewal can be done with https://github.com/stakater/Reloader or https://github.com/wave-k8s/wave

- `collector`: Add native sidecar injection behind a feature gate which is disabled by default. (#2376)

  Native sidecars are supported since Kubernetes version `1.28` and are availabe by default since `1.29`.
  To use native sidecars on Kubernetes v1.28 make sure the "SidecarContainers" feature gate on kubernetes is enabled.
  If native sidecars are available, the operator can be advised to use them by adding
  the `--feature-gates=operator.sidecarcontainers.native` to the Operator args.
  In the future this may will become availabe as deployment mode on the Collector CR. See [#3356](https://github.com/open-telemetry/opentelemetry-operator/issues/3356)

- `target allocator, collector`: Enable mTLS between the TA and collector for passing secrets in the scrape_config securely (#1669)

  This change enables mTLS between the collector and the target allocator (requires cert-manager).
  This is necessary for passing secrets securely from the TA to the collector for scraping endpoints that have authentication. Use the `operator.targetallocator.mtls` to enable this feature. See the target allocator [documentation](https://github.com/open-telemetry/opentelemetry-operator/tree/main/cmd/otel-allocator#service--pod-monitor-endpoint-credentials) for more details.

### 🧰 Bug fixes 🧰

- `collector-webhook`: Fixed validation of `stabilizationWindowSeconds` in autoscaler behaviour (#3345)

  The validation of `stabilizationWindowSeconds` in the `autoscaler.behaviour.scale[Up|Down]` incorrectly rejected 0 as an invalid value.
  This has been fixed to ensure that the value is validated correctly (should be >=0 and <=3600) and the error messsage has been updated to reflect this.

### Components

* [OpenTelemetry Collector - v0.111.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.111.0)
* [OpenTelemetry Contrib - v0.111.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.111.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.53.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.53.0)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.15.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.15.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)


## 0.110.0

### 🛑 Breaking changes 🛑

- `auto-instrumentation`: Enable multi instrumentation by default. (#3090)

  Starting with this release, the OpenTelemetry Operator now enables multi-instrumentation by default.
  This enhancement allows instrumentation of multiple containers in a pod with language-specific configurations.

  Key Changes:
    - Single Instrumentation (Default Behavior): If no container names are specified using the
      `instrumentation.opentelemetry.io/container-names` annotation, instrumentation will be applied to the first container in
      the pod spec by default. This only applies when single instrumentation injection is configured.
    - Multi-Container Pods: In scenarios where different containers in a pod use distinct technologies, users must specify the
      container(s) for instrumentation using language-specific annotations. Without this specification, the default behavior may
      not work as expected for multi-container environments.

  Compatibility:
    - Users already utilizing the `instrumentation.opentelemetry.io/container-names` annotation do not need to take any action.
      Their existing setup will continue to function as before.
    - Important: Users who attempt to configure both `instrumentation.opentelemetry.io/container-names` and language-specific annotations
      (for multi-instrumentation) simultaneously will encounter an error, as this configuration is not supported.

- `collector`: Remove ComponentUseLocalHostAsDefaultHost collector feature gate. (#3306)

  This change may break setups where receiver endpoints are not explicitly configured to listen on e.g. 0.0.0.0.
  Change \#3333 attempts to address this issue for a known set of components.
  The operator performs the adjustment for the following receivers:
  - otlp
  - skywalking
  - jaeger
  - loki
  - opencensus
  - zipkin
  - tcplog
  - udplog
  - fluentforward
  - statsd
  - awsxray/UDP
  - carbon
  - collectd
  - sapm
  - signalfx
  - splunk_hec
  - wavefront


### 💡 Enhancements 💡

- `auto-instrumentation, collector`: Add a must gather utility to help troubleshoot (#3149)

  The new utility is available as part of a new container image.

  To use the image in a running OpenShift cluster, you need to run the following command:

  ```sh
  oc adm must-gather --image=ghcr.io/open-telemetry/opentelemetry-operator/must-gather -- /usr/bin/must-gather --operator-namespace opentelemetry-operator-system
  ```

  See the [README](https://github.com/open-telemetry/opentelemetry-operator/blob/main/cmd/gather/README.md) for more details.

- `collector`: set default address for all parsed receivers (#3126)

  This feature is enabled by default. It can be disabled by specifying
  `--feature-gates=-operator.collector.default.config`.
- `operator`: Use 0.0.0.0 as otlp receiver default address (#3126)
- `collector`: Add flag to disable components when operator runs on FIPS enabled cluster. (#3315)
  Flag `--fips-disabled-components=receiver.otlp,exporter.otlp,processor.batch,extension.oidc` can be used to disable
  components when operator runs on FIPS enabled cluster. The operator uses `/proc/sys/crypto/fips_enabled` to check
  if FIPS is enabled.

- `collector`: Improves healthcheck parsing capabilities, allowing for future extensions to configure a healthcheck other than the v1 healthcheck extension. (#3184)
- `auto-instrumentation`: Add support for k8s labels such as app.kubernetes.io/name for resource attributes (#3112)

  You can opt-in as follows:
  ```yaml
  apiVersion: opentelemetry.io/v1alpha1
  kind: Instrumentation
  metadata:
    name: my-instrumentation
  spec:
    defaults:
      useLabelsForResourceAttributes: true
  ```
  The following labels are supported:
    - `app.kubernetes.io/name` becomes `service.name`
    - `app.kubernetes.io/version` becomes `service.version`
    - `app.kubernetes.io/part-of` becomes `service.namespace`
    - `app.kubernetes.io/instance` becomes `service.instance.id`


### 🧰 Bug fixes 🧰

- `auto-instrumentation`: Fix ApacheHttpd, Nginx and SDK injectors to honour their container-names annotations. (#3313)

  This is a breaking change if anyone is accidentally using the enablement flag with container names for these 3 injectors.

### Components

* [OpenTelemetry Collector - v0.110.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.110.0)
* [OpenTelemetry Contrib - v0.110.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.110.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.52.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.52.1)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.14.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.14.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.109.0

### 🚩 Deprecations 🚩

- `operator`: Deprecated `label` flag and introduced `labels-filter` flag to align the label filtering with the attribute filtering flag name. The `label` flag will be removed when #3236 issue is resolved. (#3218)

### 💡 Enhancements 💡

- `collector`: adds test for memory utilization (#3283)
- `operator`: Added reconciliation errors for webhook events. The webhooks run the manifest generators to check for any errors. (#2399)

### Components

* [OpenTelemetry Collector - v0.109.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.109.0)
* [OpenTelemetry Contrib - v0.109.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.109.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.52.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.52.1)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.14.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.14.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.108.0

### 💡 Enhancements 💡

- `auto-instrumentation`: set OTEL_EXPORTER_OTLP_PROTOCOL instead of signal specific env vars in python instrumentation (#3165)
- `collector`: Allow autoscaler targetCPUUtilization and TargetMemoryUtilization to be greater than 99 (#3258)
- `auto-instrumentation`: Not ignore the `instrumentation.opentelemetry.io/container-names` annotation when the multi-instrumentation is enabled (#3090)
- `operator`: Support for Kubernetes `1.31` version. (#3247)
- `target allocator`: introduces the global field in the TA config to allow for setting scrape protocols (#3160)

### 🧰 Bug fixes 🧰

- `auto-instrumentation`: Fix file copy for NGINX auto-instrumentation for non-root workloads. (#2726)
- `target allocator`: Retrying failed namespace informer creation in promOperator CRD watcher, then exit if creation issue cannot be resolved (#3216)
- `target allocator`: Rollback #3187 (#3242)
  This Rollsback 3187 which breaks TargetAllocator config for clusters with custom domains.
- `auto-instrumentation`: Fixes a bug that was preventing auto instrumentation from getting correct images. (#3014)
  This PR removes the restriction on the operator to only upgrade manually applied CRDs. This meant
  that resources applied by helm were not upgraded at all. The solution was to remove the restriction
  we had on querying the label app.kubernetes.io/managed-by=opentelemetry-operator, thereby upgrading
  ALL CRDs in the cluster.

- `collector`: Fixes a bug that was preventing upgrade patches from reliably applying. (#3074)
  A bug was discovered in the process of testing the PR that was failing to remove the environment
  variables introduced in the 0.104.0 upgrade. The fix was to take a deepcopy of the object and update that.

- `collector`: Don't unnecessarily take ownership of PersistentVolumes and PersistentVolumeClaims (#3042)
- `awsxray-receiver`: Switched the protocol of awsxray-receiver to UDP from TCP (#3261)

### Components

* [OpenTelemetry Collector - v0.108.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.108.0)
* [OpenTelemetry Contrib - v0.108.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.108.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.52.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.52.1)
* [Python - v0.48b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.48b0)
* [Go - v0.14.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.14.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.107.0

### 💡 Enhancements 💡

- `instrumentation`: introduced ability to set Otel resource attributes based on annotations for instrumentation (#2181)

  resource.opentelemetry.io/your-key: "your-value"


### 🧰 Bug fixes 🧰

- `collector`: Fix example for labels-filter startup parameter --label. (#3201)

### Components

* [OpenTelemetry Collector - v0.107.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.107.0)
* [OpenTelemetry Contrib - v0.107.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.107.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.52.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.52.1)
* [Python - v0.47b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.47b0)
* [Go - v0.14.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.14.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.106.0

### 🧰 Bug fixes 🧰

- `collector`: Fixes a bug where the operator would default the PDB in the wrong place. (#3198)
- `operator`: The OpenShift dashboard shown namespaces where PodMonitors or ServiceMonitors were created even if they were not associated to OpenTelemetry Collectors. (#3196)
  Now, the dashboard lists only those namespaces where there are OpenTelemetry Collectors.
- `operator`: When there were multiple OpenTelemetry Collector, the dashboard doesn't allow to select them individually. (#3189)
- `target allocator`: Fix collector to target allocator connection in clusters with proxy. (#3187)
  On clusters with global proxy the collector might fail to talk to target allocator
  because the endpoint is set to `<ta-service-name>:port` and therefore it will go to proxy
  and request might be forwarded to internet. Clusters with proxy configure `NO_PROXY` to `.svc.cluster.local` so
  the calls to this endpoint will not go through the proxy.


### Components

* [OpenTelemetry Collector - v0.106.1](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.106.1)
* [OpenTelemetry Contrib - v0.106.1](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.106.1)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.52.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.52.1)
* [Python - v0.47b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.47b0)
* [Go - v0.14.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.14.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.105.0

### 💡 Enhancements 💡

- `collector`: Create automatically an OpenShift dashboard to visualize OpenTelemetry Collector metrics (#2995)
  To enable this feature, you need to specify the `--openshift-create-dashboard` argument to the operator
- `bundle`: Create an specific bundle for OpenShift environments. (#3054)
- `collector`: Enabling ipFamilies and ipFamilyPolicy to be configured via OpenTelemetryCollector (#2958)
- `auto-instrumentation`: Add Prometheus exporter to Python auto-instrumentation (#3122)
- `collector`: Configmap, rbac, service, serviceaccount apply annotations-filter. (#3151)

### 🧰 Bug fixes 🧰

- `collector`: Remove workaround for 0.104.0 that enabled feature-gate `confmap.unifyEnvVarExpansion` when Prometheus receiver was enabled. (#3142)
- `opamp`: Fixes a bug where the collector was not being marshalled correctly by using a reference instead of a value. (#3171)
- `auto-instrumentation`: Fixes a bug statefulSet wrong service.instance.id (#3157)

### Components

* [OpenTelemetry Collector - v0.105.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.105.0)
* [OpenTelemetry Contrib - v0.105.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.105.0)
* [Java auto-instrumentation - v1.33.5](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.33.5)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.52.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.52.1)
* [Python - v0.46b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.46b0)
* [Go - v0.13.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.13.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.104.0

### 🛑 Breaking changes 🛑

- `opamp`: Adds support for v1beta1 OpenTelemetry Collector API in the OpAMP Bridge (#2985)
  This change adds support for the OpAMP Bridge to manage and apply OpenTelemetry Collectors using the v1beta1 API in
  the OpAMP Bridge. This change removes support for applying OpenTelemetry Collectors using the v1alpha1 API version.
  The v1beta1 API is the latest version of the OpenTelemetry Collector API and is the recommended version for new
  deployments.

### 💡 Enhancements 💡

- `collector`: Since collector version `0.104.0` the collector listens on `localhost` instead of `0.0.0.0` by default ([collector#8510](https://github.com/open-telemetry/opentelemetry-collector/issues/8510)). To avoid breaking changes the `component.UseLocalHostAsDefaultHost` feature-gate is disabled by the Operator.  (#3119)
- `collector`: Changes the default parser to silently fail. (#3133)
- `collector, target allocator`: If the target allocator is enabled, the collector featuregate `confmap.unifyEnvVarExpansion' is disabled. (#3119)
- `operator`: Release leader election lease on exit (#3058)
- `collector, target allocator, opamp`: Enabling PodDnsConfig for OpenTelemetry Collector, TargetAllocator and OpAMPBridge. (#2658)
- `collector`: Make the `spec.mode` field of the `OpenTelemetryCollector` Custom Resource (CR) immutable (#3055)
- `collector`: Improves the performance of port and configuration parsing in the operator (#2603)

### 🧰 Bug fixes 🧰

- `collector`: Fixes a bug where an exporter would cause a port collision (#3124)
- `collector`: Fix deletion issue of `otelcol` CR by making `spec.config.service.pipelines.processors` optional (#3075)
  This change makes `spec.config.service.pipelines.processors` in `OpenTelemetryCollector` CRD optional, aligning with OTel Collector best practices. It resolves deletion issues by providing flexibility in CRD configuration, addressing conflicts between strict validation and practical uses.
  Note: Updating the `opentelemetrycollectors.opentelemetry.io` CRD resource is required.

- `collector`: Allow annotations on service account to prevent infinite reconciliation on OpenShift and creating infinite pull secrets. (#3106)
  On OpenShift 4.16 the platform automatically adds an annotation `openshift.io/internal-registry-pull-secret-ref: <simplest-collector-dockercfg-jwq66>`
  to the service account which contains secret name with image pull secret.


### Components

* [OpenTelemetry Collector - v0.104.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.104.0)
* [OpenTelemetry Contrib - v0.104.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.104.0)
* [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.52.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.52.1)
* [Python - v0.46b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.46b0)
* [Go - v0.13.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.13.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.103.0

### 💡 Enhancements 💡

- `collector, target allocator, opamp`: Require Go 1.22 for building the operator (#2757)

### 🧰 Bug fixes 🧰

- `auto-instrumentation`: Fix webserver instrumentation log file name (#2978)

  Since webserver instrumentation 1.0.4, the configuration log file has been renamed from appdynamics_sdk_log4cxx.xml.template to opentelemetry_sdk_log4cxx.xml.template. The operator upgraded the webserver instrumentation version but haven't change the configuration file name.
- `target-allocator`: Fixes a bug that didn't automatically create a PDB for a TA with per-node strategy (#2900)

### Components

* [OpenTelemetry Collector - v0.103.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.103.0)
* [OpenTelemetry Contrib - v0.103.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.103.0)
* [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.51.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.51.0)
* [Python - v0.46b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.46b0)
* [Go - v0.13.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.13.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.102.0

### 💡 Enhancements 💡

- `collector`: Add usage metrics for the collector (#2829)
  This change will add metrics to the OpenTelemetry operator about how the collector is used in the cluster,
  it will add the following metrics to the opentelemetry-operator metrics endpoint
  ```
  opentelemetry_collector_receivers{collector_name="collector_name", namespace="ns", type="otlp"} 1
  opentelemetry_collector_exporters{collector_name="collector_name", namespace="ns", type="otlp"} 1
  opentelemetry_collector_processors{collector_name="collector_name", namespace="ns", type="otlp"} 1
  opentelemetry_collector_connectors{collector_name="collector_name", namespace="ns", type="myconnector"} 0
  opentelemetry_collector_info{collector_name="simplest",namespace="default", type="deployment"} 1
  ```


### 🧰 Bug fixes 🧰

- `collector`: Fixes a bug that was preventing regexes from being loaded correctly. Now the filter provide is exactly what's used. (#3007)
  This is technically a breaking change if a user relied on the previously broken regex functionality.
  This change will actually fix their regex to work where it didn't before. I expect that users would rather their
  regexes work than break silently.
- `collector`: Upgrades to 0.102.1 which resolves a CVE in the configgrpc package. See [here](https://github.com/open-telemetry/opentelemetry-collector/pull/10323) for more details


### Components

* [OpenTelemetry Collector - v0.102.1](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.102.1)
* [OpenTelemetry Contrib - v0.102.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.102.1)
* [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.51.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.51.0)
* [Python - v0.45b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.45b0)
* [Go - v0.13.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.13.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.101.0

### 💡 Enhancements 💡

- `operator`: Support for Kubernetes 1.30 version. (#2881)
- `collector`: Keep multiple previous versions of the Collector ConfigMap, configurable via the ConfigVersions field. (#2871)
  This change introduces a new field in the Collector ConfigMap, `ConfigVersions`, which allows users to specify the number of previous versions of the Collector ConfigMap to keep. The default value is 1, which means that the current and one previous version of the Collector ConfigMap are kept. By keeping historical versions of the configuration, we ensure that during a config upgrade the previous configuration is still available for running (non-upgraded) pods as well as for rollbacks. If we overwrite the original ConfigMap with the new configuration, any pod which restarts for any reason will get the new configuration, which makes rollouts impossible to control.
- `collector, target allocator, opamp`: Introduces a new feature gate for `operator.golang.flags` to automatically add the environment variables for GOMAXPROCS and GOMEMLIMIT (#2919, #1456)
  A new featuregate `operator.golang.flags` is added. This featuregate will allow the operator to automatically
  set GOMAXPROCS and GOMEMLIMIT equal to the CPU and Memory limit provided respectively for the pod.


### Components

* [OpenTelemetry Collector - v0.101.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.101.0)
* [OpenTelemetry Contrib - v0.101.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.101.0)
* [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.51.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.51.0)
* [Python - v0.44b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.44b0)
* [Go - v0.12.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.12.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.100.1

### 💡 Enhancements 💡

- `target allocator`: Refactor allocation strategies (#2928)
  The performance of the per-node strategy was massively improved as part of this change.

### 🧰 Bug fixes 🧰

- `operator`: Fixes an issue where the user can no longer set the webhook port (#2923)

### Components

* [OpenTelemetry Collector - v0.100.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.100.0)
* [OpenTelemetry Contrib - v0.100.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.100.0)
* [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.51.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.51.0)
* [Python - v0.44b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.44b0)
* [Go - v0.12.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.12.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.100.0

### 💡 Enhancements 💡

- `opamp`: Add healthy field at collector pool level in opamp bridge heartbeat (#2936)
- `collector`: Add support for readinessProbe on OpenTelemetryCollector CRD. (#2943)
  Add support for readinessProbe on `OpenTelemetryCollector` and its default similar to the already supported livenessProbe.

- `operator`: Enabling new Logs Enconder Configuration parameters. (#268)
- `operator`: Automatically enable RBAC creation if operator SA can create clusterroles and bindings. --create-rbac-permissions flag is noop and deprecated now. (#2588)
- `target allocator`: Added option for creating an mTLS-configured HTTPS server to fetch scrape config with real secret values. (#1669)
  The change introduces an option to create an additional HTTPS server with mTLS configuration.
  This server is specifically utilized for obtaining the scrape configuration with actual secret values.


### 🧰 Bug fixes 🧰

- `collector`: Create a Service Monitor for the monitoring service and another one for the collector service when the Prometheus exporter is used. (#2877)
  Create a Service Monitor for the collector Service when Prometheus exporter is used. A different Service Monitor is created for the monitoring service.
  This helps excluding the headless service (duplicating the metrics collection) and splits responsibilities between the two Service Monitors.
  Now, the operator.opentelemetry.io/collector-service-type label is used to differentiate the services.
  operator.opentelemetry.io/collector-monitoring-service and operator.opentelemetry.io/collector-headless-service are deprecated now.
- `target-allocator`: Fixed non-expected warnings on TA webhook. (#2685)
- `collector`: Ensure all Prometheus CRDs are installed (#2964)
- `collector`: Cleanup ClusterRoles and ClusterRoleBindings created by the operator (#2938)
  The operator uses finalizer on the collector to run the cleanup
- `collector`: Use the k8snode detector instead of kubernetes for the automatic RBAC creation for the resourcedetector (#2833)
- `collector`: When two Collectors are created with the same name but different namespaces, the ClusterRoleBinding created by the first will be overriden by the second one. (#2862)
- `collector`: Fix to reflect changes of OpenTelemetryCollector.spec.nodeSelector in the collector Pods (#2940)
  When updating `OpenTelemetryCollector.spec.nodeSelector` it was not removing previous selector from the final collector pod (Deployment/Daemonset/Statefulset).

- `collector`: Fix of Labels and Annotations filter (#2770)
- `target allocator`: Fix target allocator readiness check (#2903)

### Components

* [OpenTelemetry Collector - v0.100.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.100.0)
* [OpenTelemetry Contrib - v0.100.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.100.0)
* [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.51.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.51.0)
* [Python - v0.44b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.44b0)
* [Go - v0.12.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.12.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.99.0

### 🛑 Breaking changes 🛑

- `operator`: change java instrumentation feature gate `operator.autoinstrumentation.java` into command line flag `--enable-java-instrumentation` (#2673, #2582)
- `operator`: remove featuregate `operator.autoinstrumentation.nodejs`. Use command line flag `--enable-nodejs-instrumentation` instead (#2674)
- `operator`: remove featuregate `operator.autoinstrumentation.go`. Use command line flag `--enable-go-instrumentation` instead (#2675)
- `target allocator`: Remove `operator.collector.rewritetargetallocator` feature flag (#2796)
- `target allocator`: Drop compatibility with older target allocator versions (#1907)
  We've made a breaking change to the target allocator configuration in 0.93.0. This change removes operator
  compatibility with target allocator versions older than that. Users running more recent target allocator versions
  are unaffected.


### 🚀 New components 🚀

- `collector`: Enable reconciliation of Collector v1beta1 CRD. See [CRD changelog](./docs/reference/crd-changelog.md) for detailed information. (#2620, #1907)
  Users are expected to migrate to `otelcol.v1beta1.opentelemetry.io`.
  The support for `otelcol.v1alpha1.opentelemetry.io` will be removed in the future.
  Follow [migration guide](https://kubernetes.io/docs/tasks/extend-kubernetes/custom-resources/custom-resource-definition-versioning/#upgrade-existing-objects-to-a-new-stored-version) for upgrading already created collector instances.
  After all `otelcol.v1alpha1.opentelemetry.io` are stored as `v1beta1` update the collector CRD to store only `v1beta1`
  `kubectl patch customresourcedefinitions opentelemetrycollectors.opentelemetry.io  --subresource='status' --type='merge' -p '{"status":{"storedVersions":["v1beta1"]}}'`.
  **Only `AllNamespaces` install mode is now supported** due to the conversion webhook from `v1beta1` to `v1alpha1`.
  See [OLM docs](https://olm.operatorframework.io/docs/tasks/install-operator-with-olm/) and
  [OLM operator groups docs](https://olm.operatorframework.io/docs/advanced-tasks/operator-scoping-with-operatorgroups/).


### 💡 Enhancements 💡

- `collector`: Changes metric port logic to use intermediary struct. (#2603)
- `collector`: Remove collector v1alpha1 defaulting and validating webhooks. (#2736)
  The functionality was moved to the collector v1beta1 webhooks.

### 🧰 Bug fixes 🧰

- `auto-instrumentation`: Add attribute `service.instance.id` while pod is mutated. (#2679)
  `service.instance.id` is expected to be `<namespace>.<podName>.<containerName>`

  But while pod is created it may not have the `podName` yet at the podMutator webhooks.

  This changed to use the env var `OTEL_RESOURCE_ATTRIBUTES_POD_NAME` which will be present at runtime.
  `<namespace>.$(OTEL_RESOURCE_ATTRIBUTES_POD_NAME).<containerName>`

  Making a valid and complete value for `service.instance.id` to be added.

- `collector`: Fixes a bug that would cause errant rollouts on a non-config related change. (#2899)
- `collector`: resolves a bug that would create a junk selector for the service by merging rather than overriding. (#2873)
- `target allocator`: Fix a metric relabel config unescaping bug (#2867)
  If only metric relabel configs were present, without target relabel configs, unescaping wouldn't be applied, leading
  to invalid Target Allocator configuration.


### Components

* [OpenTelemetry Collector - v0.99.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.99.0)
* [OpenTelemetry Contrib - v0.99.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.99.0)
* [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.49.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.49.1)
* [Python - v0.44b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.44b0)
* [Go - v0.12.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.12.0-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.98.0

### 💡 Enhancements 💡

- `operator`: Add support for adding/extending otc-collector container ports. (#2763)
- `auto-instrumentation`: Support Java auto-instrumentation extensions. (#1785)

### 🧰 Bug fixes 🧰

- `target allocator`: Fix for keepequal/dropequal action (#2793)
- `collector`: Create automatically the RBAC permissions to manage replicasets when using the k8sattributesprocessor (#2823)
- `documentation`: The description for some fields was truncated in the documentation. (#2563)

### Components

* [OpenTelemetry Collector - v0.98.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.98.0)
* [OpenTelemetry Contrib - v0.98.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.98.0)
* [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.49.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.49.1)
* [Python - v0.44b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.44b0)
* [Go - v0.10.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.10.1-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.97.1

### 🧰 Bug fixes 🧰

- `collector`: Introduces ability to detect presence of Prometheus CRDs to dynamically add to scheme to prevent startup issues. (#2180)

### Components

* [OpenTelemetry Collector - v0.97.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.97.0)
* [OpenTelemetry Contrib - v0.97.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.97.0)
* [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
* [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
* [Node.JS - v0.49.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.49.1)
* [Python - v0.44b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.44b0)
* [Go - v0.10.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.10.1-alpha)
* [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
* [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.97.0

### 🛑 Breaking changes 🛑

- `operator`: change nginx instrumentation feature gate operator.autoinstrumentation.nginx into command line flag --enable-nginx-instrumentation (#2582, #2676)
- `operator`: remove featuregate `operator.autoinstrumentation.python`. Use command line flag `--enable-python-instrumentation` instead (#2582, #2672)
- `target allocator`: Promote `operator.collector.rewritetargetallocator` feature flag to stable (#2796)

### 💡 Enhancements 💡

- `auto-instrumentation`: Bump NodeJS autoinstrumentations dependency to a version that supports enabling selected instrumentations via environment variable. (#2622)
  See [the documentation](https://github.com/open-telemetry/opentelemetry-js-contrib/tree/main/packages/auto-instrumentations-node#usage-auto-instrumentation) for details.
  Usage example: `export OTEL_NODE_ENABLED_INSTRUMENTATIONS="http,nestjs-core"`.

- `auto-instrumentation`: CronJob name propagated to the OTEL Service Name (#2716)
  When instrumenting a `CronJob` it would generate a `Job` and then a `Pod`.
  Previously it would use the `Job` name as the Service name, generating too many different services on each cron execution.
  This release fixed to collect the `Job` parent's name, if it has one.

- `instrumentation`: Instrumentation now automatically add node and pod ips as env vars `OTEL_NODE_IP` and `OTEL_POD_IP` to instrumented containers. (#2769)
- `auto-instrumentation`: Remove NodeJS autoinstrumentation dev dependencies to reduce image size (#2802)
- `instrumentation`: Remove env var prefix validation (#2768)

### 🧰 Bug fixes 🧰

- `collector`: Fix the RBAC resources creation when the processor was only enabled (#2788)
- `operator`: Added missing label for Service/Pod Monitors (#2251)
- `instrumentation`: Don't preserve ownership of files copied from the autoinstrumenation image. This avoids issues when instrumenting workloads running as non-root (#2655)
- `opamp bridge`: Fix opamp bridge configmap "app.kubernetes.io/version" label to be generated in the same way as other resource version labels (#2583)

### Components

- [OpenTelemetry Collector - v0.97.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.97.0)
- [OpenTelemetry Contrib - v0.97.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.97.0)
- [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
- [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
- [Node.JS - v0.49.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.49.1)
- [Python - v0.44b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.44b0)
- [Go - v0.10.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.10.1-alpha)
- [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
- [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.96.0

### 🛑 Breaking changes 🛑

- `operator`: change dotnet instrumentation feature gate into command line flag --enable-dotnet-instrumentation (#2582, #2671)

### 💡 Enhancements 💡

- `operator`: Created ability to filter out Annotations (#2627)

### 🧰 Bug fixes 🧰

- `target allocator`: Fix per-node target allocation for targets from endpointslices (#2718)
  The per-node target allocation strategy was not matching endpointslice entries for with a `kind` of Node, such as those for the kubelet metrics created by the prometheus operator
- `operator`: Removes UPDATE from pod mutating admission webhook since it only needs to mutate on pod CREATE events. (#1514)
  The pod webhook currently modifies the pod spec in invalid ways on UPDATE events, and UPDATES are not necessary in the webhook.

### Components

- [OpenTelemetry Collector - v0.96.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.96.0)
- [OpenTelemetry Contrib - v0.96.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.96.0)
- [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
- [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
- [Node.JS - v0.46.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.46.0)
- [Python - v0.44b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.44b0)
- [Go - v0.10.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.10.1-alpha)
- [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
- [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.95.0

### 🛑 Breaking changes 🛑

- The operator now requires CRUD permissions for PersistentVolume and PersistentVolumeClaim. See #2575 for details. The official kustomize manifests and Helm Chart will include this change, otherwise it will need to be applied manually.
- `operator`: remove featuregate `EnableApacheHTTPAutoInstrumentationSupport`. Use command line flag `--enable-apache-httpd-instrumentation` instead (#2582, #2670)
- `operator`: change multi instrumentation feature gate into command line flag --enable-multi-instrumentation (#2582)

### 💡 Enhancements 💡

- `operator`: Allow for label selectors on the daemonset through update status (#2605)

### 🧰 Bug fixes 🧰

- `operator`: propagate otel name label down to selector of ta resources (#2598)
- `operator`: fixes an error in conversion from v1alpha1 to v1beta1 (#2689)
- `operator`: Fixes a panic on exporter prometheus endpoint not valid (#2628)
- `operator`: Fixed HPA deletion (#2568, #2587, #2651)

### Components

- [OpenTelemetry Collector - v0.95.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.95.0)
- [OpenTelemetry Contrib - v0.95.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.95.0)
- [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
- [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
- [Node.JS - v0.46.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.46.0)
- [Python - v0.44b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.44b0)
- [Go - v0.10.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.10.1-alpha)
- [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
- [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.94.0

### 💡 Enhancements 💡

- `target allocator`: Add new "per node" allocation strategy to target allocator. This strategy will allocate targets to nodes on which given target resides. It should only be used conjunction with the daemonset mode. (#1828)

### 🧰 Bug fixes 🧰

- `operator`: Fixed handling of protocol in exposed ports. (#2619)
  Make distinction not only on the port number, but also on protocol. This fix allows to have multiple exposed
  ServicePorts with the same port number, but different protocols.

- `operator`: Fixed handling of exposed port protocol in syslog, tcplog and udplog receivers. (#767, #2619)
  Please note that the operator currently exposes just one port (tcp or udp) of syslog receiver due to the current
  receiver implementation (patches are welcome).

- `operator`: Fixing WATCH_NAMESPACE for a single namespace value (#2589)

### Components

- [OpenTelemetry Collector - v0.94.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.94.0)
- [OpenTelemetry Contrib - v0.94.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.94.0)
- [Java auto-instrumentation - v1.32.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.1)
- [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
- [Node.JS - v0.46.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.46.0)
- [Python - v0.43b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.43b0)
- [Go - v0.10.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.10.1-alpha)
- [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
- [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)

## 0.93.0

### 🛑 Breaking changes 🛑

This version brings stable semantic convention for network and HTTP. It includes new metrics and attributes names.

- `target allocator`: Use standard K8s label selectors for Prometheus CRs in target allocator config (#1907)
  This is a breaking change only for users of standalone target allocator. Operator users are unaffected.
  The operator is still compatible with previous target allocator versions, and will be for the next 3 releases.
- `target allocator`: Use recommended interfaces(resource selector) by the prometheus-operator for watching CRs. (#2309)
  The target allocator now requires get/list/watch permissions for namespaces. Update your RBAC permissions for the attached role, if necessary.

### 💡 Enhancements 💡

- `operator`: Add SharedProcessNamespace capabilities to the OpenTelemetryCollector CRD (#2472)
- `opamp bridge`: Added env variable parsing to opamp bridge config loading (#2577)
- `target allocator`: Set the default filter strategy in the CRD (#2477)
- `operator, target allocator`: Adding a feature flag to disable default prometheus annotations (#2554)

### 🧰 Bug fixes 🧰

- `operator`: Fix annotations required by the OpenShift Operator Hub (#2557)

### Components

- [OpenTelemetry Collector - v0.92.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.93.0)
- [OpenTelemetry Contrib - v0.92.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.93.0)
- [Java auto-instrumentation - v1.32.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.0)
- [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
- [Node.JS - v0.46.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.46.0)
- [Python - v0.43b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.43b0)
- [Go - v0.10.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.10.0-alpha)
- [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
- [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)]

## 0.92.1

### 💡 Enhancements 💡

- `operator`: Adds deployment rollout strategy to CRD fields (#2512)

### 🧰 Bug fixes 🧰

- `operator`: Fix ClusterRole and ClusterRoleBinding reconciliation (#2525)

## 0.92.0

### 🛑 Breaking changes 🛑

- `target allocator`: Use standard K8s label selectors for collectors in target allocator config (#2422)
  This is a breaking change only for users of standalone target allocator. Operator users are unaffected.
  The operator is still compatible with previous target allocator versions, and will be for the next 3 releases.

- `target allocator`: Use container securityContext for target allocator (#2490)
  This is really a bug fix, as the current behaviour is not intended. We've marked it as breaking in case anyone started depending on it.

### 💡 Enhancements 💡

- `operator`: Automate the creation of the permissions needed by the resourcedetection processor (#2393)
- `operator`: Automate the creation of the permissions needed by the k8sattributes processor (#2395)
- `target allocator`: Change default allocation and filtering strategy (#2477)
- `operator`: Introduce common fields to the v1alpha2 types that can be reused for any CRDs. (#901)
- `target allocator`: Use Pod securityContext for target allocator (#2495)
  Bring back PodSecurityContext as it was removed in the previous changes.
- `bridge`: Sets pods in the component health map (#2489)
  this change adds a requirement for a new permission for the bridge to list and get pods.

### Components

- [OpenTelemetry Collector - v0.92.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.92.0)
- [OpenTelemetry Contrib - v0.92.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.92.0)
- [Java auto-instrumentation - v1.32.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.0)
- [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
- [Node.JS - v0.46.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.46.0)
- [Python - v0.43b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.43b0)
- [Go - v0.10.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.10.0-alpha)
- [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
- [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)]

## 0.91.0

### 🛑 Breaking changes 🛑

- `target allocator`: Remove configuration hot reloading from target allocator (#2032)
  This only affects use of target allocator without the operator.

### 💡 Enhancements 💡

- `target allocator`: Create ServiceMonitor to monitor target allocator (#2311)
- `collector`: Add Loki parser to extract loki service port from config (#1825)
- `operator`: Bump Apache httpd version (#2463)
- `operator`: Bump NodeJS dependencies. (#2459)
- `operator`: Bump python autoinstrumentation version to 1.22.0/0.43b0 (#2460)
- `operator`: Add version label to target allocator resources (#2454)
- `operator`: Support for Kubernetes 1.29 version. (#2458)
- `target allocator`: PDB support for target allocator (#2261)
- `operator`: enables the operator to create subject access reviews for different required permissions.(#2426)

### 🧰 Bug fixes 🧰

- `target allocator`: Fix ServiceAccount naming for target allocator (#2443)
- `operator`: add missing appProtocol in opencensus receiver(#2487)

### Components

- [OpenTelemetry Collector - v0.91.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.91.0)
- [OpenTelemetry Contrib - v0.91.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.91.0)
- [Java auto-instrumentation - v1.32.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.0)
- [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
- [Node.JS - v0.46.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.46.0)
- [Python - v0.43b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.43b0)
- [Go - v0.8.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.8.0-alpha)
- [ApacheHTTPD - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)
- [Nginx - 1.0.4](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.4)]

## 0.90.0

### 💡 Enhancements 💡

- `autoinstrumentation`: Bump OpenTelemetry .NET Automatic Instrumentation to 1.2.0 (#2382)
- `operator`: add liveness probe to target allocator deployment generation (#2258)
- `operator`: added reconciliation errors for CRD events (#1972)
- `operator`: removes the old way of running autodetection for openshift routes being available (#2108)
- `bridge`: adds request headers to the opamp bridge config (#2410)
- `bridge`: adds Headers to opamp bridge spec and configmap generation (#2410)
- `operator`: Create PodMonitor when deploying collector in sidecar mode and Prometheus exporters are used. (#2306)
- `operator`: add readiness probe to target allocator deployment generation (#2258)
- `target allocator`: add readyz endpoint to TA (#2258)
- `target allocator`: add target allocator securityContext configuration (#2397)
- `target allocator`: Use only target address for allocation in consistent-hashing strategy (#2280)

### 🧰 Bug fixes 🧰

- `operator`: fixes ability to do a foreground cascading delete (#2364)
- `operator`: fix error logging in collector container creation (#2420)
- `operator`: lifecycle spec removed from cloned initContainer (#2366)
- `operator`: add missing pod in the rbac (#1679)
- `operator`: check if service account specified in otelcol before creating service account resource for collectors (#2372)
- `target allocator`: Save targets discovered before collector instances come up (#2350)

### Components

- [OpenTelemetry Collector - v0.90.1](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.90.1)
- [OpenTelemetry Contrib - v0.90.1](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.90.1)
- [Java auto-instrumentation - v1.32.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.32.0)
- [.NET auto-instrumentation - v1.2.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.2.0)
- [Node.JS - v0.44.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.44.0)
- [Python - v0.41b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.41b0)
- [Go - v0.8.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.8.0-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)
- [Nginx - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)]

## 0.89.0

### 🛑 Breaking changes 🛑

- `autoinstrumentation`: Bump Go auto instrumentation version to v0.8.0-alpha (#2358)
  The default export protocol was switched from `grpc` to `http/proto`
- `target allocator`: Disable configuration hot reload (#2032)
  This feature can be re-enabled by passing the --reload-config flag to the target allocator.
  However, this is deprecated and will be removed in an upcoming release.

### 💡 Enhancements 💡

- `target allocator`: add healthcheck endpoint to TA (#2258)
- `OpAMP Bridge`: Sends a heartbeat from the bridge and brings the annotation to spec. (#2132)
- `operator`: Added updateStrategy for DaemonSet mode. (#2107)
- `operator`: add target allocator affinity configuration (#2263)
- `Operator`: Added the service.instance.id as the pod.UID into the traces resource Env. (#1921)
- `operator`: Support configuring images via RELATED*IMAGE* environment variables (#2326)
- `target allocator`: Declare and use ContainerPort for Target Allocator (#2312)
- `target allocator`: Add logging for prometheus operator in TargetAllocator's config generator (#2348)

### 🧰 Bug fixes 🧰

- `target allocator`: Update file watcher to detect file write events (#2349)
- `target allocator`: Run the target allocator as a non-root user (#738)
  Some Kubernetes configurations do not allow running images as root, so
  provide a non-zero UID in the Docker image.

- `operator`: Truncate `sidecar.opentelemetry.io/injected` sidecar pod label to 63 characters (#1031)

### Components

- [OpenTelemetry Collector - v0.89.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.89.0)
- [OpenTelemetry Contrib - v0.89.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.89.0)
- [Java auto-instrumentation - v1.31.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.31.0)
- [.NET auto-instrumentation - v1.1.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.1.0)
- [Node.JS - v0.44.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.44.0)
- [Python - v0.41b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.41b0)
- [Go - v0.8.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.8.0-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)
- [Nginx - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)]

## 0.88.0

### 🛑 Breaking changes 🛑

- `OpAMP Bridge`: Currently, the bridge doesn't adhere to the spec for the naming structure. This changes the bridge to use the <namespace>/<otelcol> structure as described. (#2131)
  - Updates the bridge to get collectors using the reporting annotation
  - Fixes a bug where we were using the incorrect structure for the collectors

### 💡 Enhancements 💡

- `operator-opamp-bridge`: Creates the CRD for the OpAMPBridge resource (#1368)
- `autoinstrumentation`: Bump OpenTelemetry .NET Automatic Instrumentation to 1.1.0 (#2252)
- `operator`: Bump NodeJS dependencies. Also, increase the size of the default size for the volume used to copy the autoinstrumentation libraries from 150M to 200M (#2240, #2237)

### 🧰 Bug fixes 🧰

- `Operator`: Fixed the labeling process which was broken at the moment to capture the current image tag when the users set the sha256 reference. (#1982)
- `target allocator`: reset kubeconfig to empty string when using in-cluster config (#2262)

### Components

- [OpenTelemetry Collector - v0.88.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.88.0)
- [OpenTelemetry Contrib - v0.88.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.88.0)
- [Java auto-instrumentation - v1.31.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.31.0)
- [.NET auto-instrumentation - v1.1.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.1.0)
- [Node.JS - v0.44.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.44.0)
- [Python - v0.41b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.41b0)
- [Go - v0.7.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.7.0-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)
- [Nginx - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)]

## 0.87.0

### 🛑 Breaking changes 🛑

- `OpAMP Bridge`: This PR simplifies the bridge's configuration and logging by renaming and removing fields. (#1368)
  `components_allowed` => `componentsAllowed`
  :x: `protocol` which is now inferred from endpoint
  capabilities `[]string` => `map[Capability]bool` for enhanced configuration validation
- `operator`: Enable Target Allocator Rewrite by default (#2208)
  See [the documentation](/docs/target-allocator/README.md) for details.
  Use the `--feature-gates=-operator.collector.rewritetargetallocator` command line option to switch back to the old behaviour.

### 💡 Enhancements 💡

- `operator`: updating the operator to use the Collector's debug exporter in replacement of the deprecated logging exporter (#2130)
- `operator`: Publish operator images for I IBM P/Z (linux/s390x,linux/ppc64le) architectures. (#2215)
- `Documentation`: Add diagrams to Target Allocator Readme. (#2229)
- `target allocator`: Add rate limiting for scrape config updates (#1544)

### 🧰 Bug fixes 🧰

- `operator`: Set the security context for the init containers of the Apache HTTPD instrumentation (#2050)

### Components

- [OpenTelemetry Collector - v0.87.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.87.0)
- [OpenTelemetry Contrib - v0.87.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.87.0)
- [Java auto-instrumentation - v1.30.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.30.0)
- [.NET auto-instrumentation - v1.0.2](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.0.2)
- [Node.JS - v0.41.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.41.1)
- [Python - v0.41b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.41b0)
- [Go - v0.7.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.7.0-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)
- [Nginx - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)]

## 0.86.0

### 🛑 Breaking changes 🛑

- `operator`: Get rid of autoscaling/v2beta2 (#2145)
  Kubernetes 1.23 is the minimum available version everywhere after 1.22 deprecation,
  due to it, the minimum required version has been updated to it, dropping support for
  autoscaling/v2beta2

### 💡 Enhancements 💡

- `operator`: Add support for multi instrumentation (#1717)
- `operator`: Implementation of new Nginx autoinstrumentation. (#2033)
- `operator`: Add PDB support for OpenTelemetryCollector (#2136)
  This PR adds support for PodDisruptionBudgets when OpenTelemetryCollector is deployed
  as `deployment` or `statefulset`.
- `operator`: Add support for Tolerations on target allocator (#2172)
- `autoinstrumentation`: Bump OpenTelemetry .NET Automatic Instrumentation to 1.0.2 (#2168)
- `target allocator`: Enable discovery manager metrics in target allocator (#2170)
- `target allocator`: Allow target allocator to be completely configured via the config file (#2129)
- `operator`: Propagate proxy environment variables to operands. (#2146)
- `autoinstrumentation`: Bump python autoinstrumentation version to 1.20.0/0.41b0 (#2192)

### 🧰 Bug fixes 🧰

- `autoinstrumentation`: Fix .NET Automatic Instrumentation for alpine based images configured by namespace annotations (#2179)
- `operator`: fixes scenario where an old CRD would cause the operator to default to an unmanaged state (#2039)
- `target allocator`: Rebuild targets on scrape config regex-only changes (#1358, #1926)

### Components

- [OpenTelemetry Collector - v0.86.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.86.0)
- [OpenTelemetry Contrib - v0.86.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.86.0)
- [Java auto-instrumentation - v1.30.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.30.0)
- [.NET auto-instrumentation - v1.0.2](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.0.2)
- [Node.JS - v0.41.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.41.1)
- [Python - v0.41b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.41b0)
- [Go - v0.3.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.3.0-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)
- [Nginx - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)]

## 0.85.0

### 💡 Enhancements 💡

- `autoinstrumentation`: .NET Automatic Instrumentation support for Alpine-based images (#1849)
- `operator`: Allow the collector CRD to specify a list of configmaps to mount (#1819)
- `autoinstrumentation`: Bump Go auto-instrumentation support to v0.3.0-alpha. (#2123)
- `operator`: Introduces a new method of reconciliation to reduce duplication and complexity (#1959)

### 🧰 Bug fixes 🧰

- `operator`: Run the upgrade mechanism when there is a change in an instance to ensure it is upgraded. This is useful for cases where the instance uses the unmanaged state, the operator is upgraded and the instance changes to use a managed state. (#1890)

### Components

- [OpenTelemetry Collector - v0.85.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.85.0)
- [OpenTelemetry Contrib - v0.85.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.85.0)
- [Java auto-instrumentation - v1.30.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.30.0)
- [.NET auto-instrumentation - v1.0.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.0.0)
- [Node.JS - v0.41.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.41.1)
- [Python - v0.40b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.40b0)
- [Go - v0.3.0-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.3.0-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)

## 0.84.0

### 💡 Enhancements 💡

- `autoinstrumentation`: Bump dotnet instrumentation version to 1.0.0 (#2096)
- `operator`: Remove default cpu and mem requests and limits from target allocator to match otel-collector behaviour (#1914)
  To preserve the old behaviour for the case when the requests/limits were not explicitely set during the deployment, make sure to set the requests/limits of 100m/200m for CPU and 250Mi/500Mi for memory.
- `operator`: Create ServiceMonitors when the Prometheus exporters are used. (#1963)
- `operator`: Run end-to-end tests on Kubernetes 1.28 (#2047)
- `operator`: Limit auto-instrumentation emptydir volume size (#2044)
- `operator`: Make OpenShift routes work with missing hostname (#2074)
  If the Ingress hostname is not specified OpenShift route hostname is set to `<port-name>-<otel-cr-name>-route-<otel-cr-namespace>-basedomain`.

### 🧰 Bug fixes 🧰

- `operator`: Avoid running the auto-instrumentation pod mutator for pods already auto-instrumented (#1366)
- `autoinstrumentation`: Allow the usage of the Apache HTTPD autoinstrumentation to be run as non-root user. Change the files permission to allow their copy from a non-root user. (#2068)
- `operator`: Fixes reconciling otel-collector service's internal traffic policy changes. (#2061)
- `operator`: Make OpenShift Route work with gRPC receivers by using h2c appProtocol (#1969)

### Components

- [OpenTelemetry Collector - v0.84.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.84.0)
- [OpenTelemetry Contrib - v0.84.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.84.0)
- [Java auto-instrumentation - v1.29.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.29.0)
- [.NET auto-instrumentation - v1.0.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.0.0)
- [Node.JS - v0.41.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.41.1)
- [Python - v0.40b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.40b0)
- [Go - v0.2.2-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.2.2-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)

## 0.83.0

### 🛑 Breaking changes 🛑

- `operator`: Make sure OTLP export can report data to OTLP ingress/route without additional configuration (#1967)
  The ingress can be configured to create a single host with multiple paths or
  multiple hosts with subdomains (one per receiver port).
  The path from OpenShift route was removed.
  The port names are truncate to 15 characters. Users with custom receivers
  which create ports with longer name might need to update their configuration.

### 💡 Enhancements 💡

- `operator`: Add `AdditionalContainers` to the collector spec allowing to configure sidecar containers. This only applies to Deployment/StatefulSet/DeamonSet deployment modes of the collector. (#1987)
- `operator`: Add flag to enable support for the pprof server in the operator. (#1997)
- `operator`: Set the level 4 of capabilities in the CSV for the OpenTelemetry Operator. (#2002)
- `autoinstrumentation`: Bump OpenTelemetry .NET Automatic Instrumentation to 1.0.0-rc.2 (#2030)
- `operator`: Use scratch as the base image for operator (#2011)
- `operator`: Bump Golang to 1.21 (#2009)
- `operator`: Daemonsets can be instrumented so the generated servicename should use their name for better discoverability (#2015)

### 🧰 Bug fixes 🧰

- `operator`: fixes bug introduced in v0.82.0 where Prometheus exporters weren't being generated correctly (#2016)

### Components

- [OpenTelemetry Collector - v0.83.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.83.0)
- [OpenTelemetry Contrib - v0.83.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.83.0)
- [Java auto-instrumentation - v1.29.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.29.0)
- [.NET auto-instrumentation - v1.0.0-rc.2](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.0.0-rc.2)
- [Node.JS - v0.41.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.41.1)
- [Python - v0.40b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.40b0)
- [Go - v0.2.2-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.2.2-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)

## 0.82.0

### 🛑 Breaking changes 🛑

- `operator`: Remove legacy OTLP HTTP port (#1954)

### 💡 Enhancements 💡

- `operator`: Expose the Prometheus exporter port in the OpenTelemetry Collector container when it is used in the configuration. (#1689)
- `operator`: Add the ability to the operator to create Service Monitors for the OpenTelemetry Collectors in order to gather the metrics they are generating (#1768)
- `target allocator`: Add support for environment variables in target allocator config.
  (#1773)
- `operator`: Add a GitHub Actions Workflow to build and publish the operator bundle images (#1879)
- `operator`: Add a new field called `managementState` in the OpenTelemetry Collector CRD. (#1881)
- `operator`: When an user specifies the monitoring port for their collector in the configuration, the monitoring service uses that port. (#1931)
- `operator`: Add support for TopologySpreadConstraints & nodeSelector on collector and target allocator (#1899)
- `autoinstrumentation`: Bump dotnet dependency to 1.0.0-rc.1 (#1978)
- `autoinstrumentation`: Bump opentelemetry-go-instrumentation image to v0.2.2-alpha (#1915)
- `autoinstrumentation`: Bumps java autoinstrumentation version to 1.28.0 (#1918)
- `autoinstrumentaion`: Bump NodeJS dependencies to 1.15.1/0.41.1 (#1977)
- `autoinstrumentation`: Bump python packages to 1.19.0/0.40b0 (#1930)
- `target allocator`: Restart target allocator when its configuration changes (#1882)
- `target allocator`: Make the Target Allocator default scrape interval for Prometheus CRs configurable (#1925)
  Note that this only works for Prometheus CRs, raw Prometheus configuration from the receiver uses its own settings.
- `operator`: Set securityContext on injected initContainer based on existing containers. (#1084, #1058)
- `Documentation`: Update OTel Operator and Target Allocator readmes. (#1952)

### 🧰 Bug fixes 🧰

- `operator`: Fix port name matching between ingress/route and service. All ports are truncated to 15 characters. If the port name is longer it is changed to port-%d pattern. (#1954)
- `operator`: Fix for issue #1893 (#1905)

### Components

- [OpenTelemetry Collector - v0.82.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.82.0)
- [OpenTelemetry Contrib - v0.82.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.82.0)
- [Java auto-instrumentation - v1.28.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.28.0)
- [.NET auto-instrumentation - v1.0.0-rc.1](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v1.0.0-rc.1)
- [Node.JS - v0.41.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.41.1)
- [Python - v0.40b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.40b0)
- [Go - v0.2.2-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.2.2-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)

## 0.81.0

### 💡 Enhancements 💡

- `operator`: Create index image to be used as a Catalog. (#1823)

### 🧰 Bug fixes 🧰

- `operator`: Fix `.sampler.type` being incorrectly required for Instrumentation (#1886)
- `receivers`: Skip service port for scraper receivers (#1866)

### Components

- [OpenTelemetry Collector - v0.81.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.81.0)
- [OpenTelemetry Contrib - v0.81.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.81.0)
- [Java auto-instrumentation - v1.26.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.26.0)
- [.NET auto-instrumentation - v0.7.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.7.0)
- [Node.JS - v0.40.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.40.0)
- [Python - v0.39b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.39b0)
- [Go - 0.2.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.2.1-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)

## 0.80.0

### 💡 Enhancements 💡

- `collector`: Add Skywalking parser to extract skywalking service port from config (#1634)
- `target allocator`: Only admit configurations where Target Allocator actually has targets (#1859)
- `target allocator`: Populate credentials for Prometheus CR (service and pod monitor) scrape configs. (#1669)
- `collector`: Adds ability to set init containers for collector (#1684)
- `operator`: Adding more tests to validate existence of init containers. (#1826)
- `operator`: For Apache HTTPD instrumentation, use latest instrumentation library v1.0.3. (#1827)
- `autoinstrumentation/nodejs`: Bump python packages to 1.14.0/0.40.0 (#1790)
- `samplers`: Add ParentBasedJaegerRemote sampler & validate argument (#1801)
- `operator`: Operator-sdk upgrade to v1.29.0 (#1755)

### 🧰 Bug fixes 🧰

- `operator`: Fix for #1820 and #1821 plus added covering unit tests. (#1847)
- `operator`: Fix the upgrade mechanism to not crash when one OTEL Collector instance uses the old approach to set the autoscaler. (#1799)
- `target allocator`: Fix the empty global scrape interval in Prometheus CR watcher, which causes configuration unmarshalling to fail. (#1811)

### 🚀 New components 🚀

- `operator`: Instrumentation crd for Nginx auto-instrumentation. (#1853)

### Components

- [OpenTelemetry Collector - v0.80.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.80.0)
- [OpenTelemetry Contrib - v0.80.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.80.0)
- [Java auto-instrumentation - v1.26.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.26.0)
- [.NET auto-instrumentation - v0.7.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.7.0)
- [Node.JS - v0.40.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.40.0)
- [Python - v0.39b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.39b0)
- [Go - 0.2.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.2.1-alpha)
- [ApacheHTTPD - 1.0.3](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.3)

## 0.79.0

### 💡 Enhancements 💡

- `nodejs autoinstrumentation`: Prometheus metric exporter support for nodejs autoinstrumentation (#1798)
- `operator`: Add service version injection (#1670)
  Adds the ability to inject the service version into the environment of the instrumented application.
- `operator`: Added readyReplicas field to the status section and added Current,Desired and Image to the get operation. (#1355)

### 🧰 Bug fixes 🧰

- `operator`: The OpenTelemetry Collector version is not shown properly in the status field if no upgrade routines are performed. (#1802)

### Components

- [OpenTelemetry Collector - v0.79.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.79.0)
- [OpenTelemetry Contrib - v0.79.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.79.0)
- [Java auto-instrumentation - v1.26.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.26.0)
- [.NET auto-instrumentation - v0.7.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.7.0)
- [Node.JS - v0.39.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.39.1)
- [Python - v0.39b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.39b0)
- [Go - 0.2.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.2.1-alpha)
- [ApacheHTTPD - 1.0.2](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.2)

## 0.78.0

### 💡 Enhancements 💡

- `autoinstrumentaiton/nodejs`: Bump js packages to latest versions (#1791)
- `autoinstrumentation/python`: Bump python packages to 1.18.0/0.39b0 (#1790)
- `operator`: Added all webhook instrumentation logic, e2e tests, readme (#1444)
- `Autoscaler`: Support scaling on Pod custom metrics. (#1560)
- `targetallocator`: Set resource requests/limits for TargetAllocator (#1103)
- `operator`: provide default resource limits for go sidecar container (#1732)
- `operator`: Propagate Metadata.Annotations to PodSpec.Annotations (#900)
- `operator`: Improve config validation for prometheus receiver and target allocator (#1581)

### 🧰 Bug fixes 🧰

- `operator`: fixes a previously undocumented behavior that a collector could not override the collector's app name (#1777)
- `operator`: Fix issue where the operator's released image did not correctly set the default go auto-instrumentation version (#1757)
- `pkg/collector, pkg/targetallocator`: fix issues related to prometheus relabel configs when target allocator is enabled (#958, #1622, #1623)

### Components

- [OpenTelemetry Collector - v0.78.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.78.0)
- [OpenTelemetry Contrib - v0.78.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.78.0)
- [Java auto-instrumentation - v1.26.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.26.0)
- [.NET auto-instrumentation - v0.7.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.7.0)
- [Node.JS - v0.39.1](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.39.1)
- [Python - v0.39b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.39b0)
- [Go - 0.2.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.2.1-alpha)
- [ApacheHTTPD - 1.0.2](https://github.com/open-telemetry/opentelemetry-cpp-contrib/releases/tag/webserver%2Fv1.0.2)

## 0.77.0

### 💡 Enhancements 💡

- `operator`: Add support for Go auto instrumentation (#1555)
- `operator`: Add liveness probe configs (#760)
- `operator`: set default resource limits for instrumentation init containers (#1407)
- `github actions`: Publish image to dockerhub too (#1708)
- `instrumentation`: Bump Go Instrumentation image from `v0.2.0-alpha` to `v0.2.1-alpha` (#1740)

### 🧰 Bug fixes 🧰

- `operator`: fixes a bug where setting the http_sd_config would crash the configmap replacement. (#1742)

### Components

- [OpenTelemetry Collector - v0.77.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.77.0)
- [OpenTelemetry Contrib - v0.77.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.77.0)
- [Java auto-instrumentation - v1.25.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.25.0)
- [.NET auto-instrumentation - v0.7.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.7.0)
- [Node.JS - v0.38.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.38.0)
- [Python - v0.38b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.38b0)
- [Go - 0.2.1-alpha](https://github.com/open-telemetry/opentelemetry-go-instrumentation/releases/tag/v0.2.1-alpha)

## 0.76.1

### 💡 Enhancements 💡

- `operator`: add support for `lifecycle` hooks and `terminationGracePeriodSeconds` in collector spec. (#1618)
- `autoinstrumentation`: Bump OpenTelemetry .NET Automatic Instrumentation to 0.7.0 (#1672)
- `autoinstrumentation`: Bump nodejs dependencies to latest versions (#1682)
- `pkg/instrumentation`: Add dotnet instrumentation capability behind a feature gate which is enabled by default. (#1629)
- `operator`: Add ability to use feature gates in the operator (#1619)
- `autoinstrumentation`: Add metrics exporter to Node.JS autoinstrumentation (#1627)
- `autoinstrumentation`: Bump nodejs dependencies to latest versions (#1626)
- `pkg/instrumentation`: Add java instrumentation capability behind a feature gate which is enabled by default. (#1695)
- `pkg/instrumentation`: Add nodejs instrumentation capability behind a feature gate which is enabled by default. (#1697)
- `operator`: Introduces a new feature flag "`operator.collector.rewritetargetallocator`" that allows an operator to add the target_allocator configuration to the collector configuration (#1581)
  Note that the ConfigToPromConfig function in pkg/targetallocator/adapters now correctly returns the prometheus receiver config
  in accordance with its docstring. It used to erroneously return the actual Prometheus config from a level lower.

- `pkg/instrumentation`: Add python instrumentation capability behind a feature gate which is enabled by default. (#1696)

### 🧰 Bug fixes 🧰

- `target allocator`: fix updating scrape configs (#1415)

### Components

- [OpenTelemetry Collector - v0.76.1](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.76.1)
- [OpenTelemetry Contrib - v0.76.1](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.76.1)
- [Java auto-instrumentation - v1.25.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.25.0)
- [.NET auto-instrumentation - v0.7.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.7.0)
- [Node.JS - v0.38.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.38.0)
- [Python - v0.38b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.38b0)

## 0.75.0

### 💡 Enhancements 💡

- `operator`: Add ability to use feature gates in the operator (#1619)
- `autoinstrumentation`: Add metrics exporter to Node.JS autoinstrumentation (#1627)
- `autoinstrumentation`: Bump nodejs dependencies to latest versions (#1626)
- `autoinstrumentation`: Bump python dependencies to latest versions (#1640)

### Components

- [OpenTelemetry Collector - v0.75.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.75.0)
- [OpenTelemetry Contrib - v0.75.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.75.0)
- [Java auto-instrumentation - v1.24.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.24.0)
- [.NET auto-instrumentation - v0.6.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.6.0)
- [Node.JS - v0.37.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.37.0)
- [Python - v0.38b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.38b0)

## 0.74.0

### Components

- [OpenTelemetry Collector - v0.74.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.74.0)
- [OpenTelemetry Contrib - v0.74.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.74.0)
- [Java auto-instrumentation - v1.23.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.23.0)
- [.NET auto-instrumentation - v0.6.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.6.0)
- [Node.JS - v0.34.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.34.0)
- [Python - v0.36b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.36b0)

## 0.73.0

### 💡 Enhancements 💡

- `target allocator`: Use jsoniter to marshal json (#1336)

### Components

- [OpenTelemetry Collector - v0.73.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.73.0)
- [OpenTelemetry Contrib - v0.73.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.73.0)
- [Java auto-instrumentation - v1.23.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.23.0)
- [.NET auto-instrumentation - v0.6.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.6.0)
- [Node.JS - v0.34.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.34.0)
- [Python - v0.36b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.36b0)

## 0.72.0

### 🛑 Breaking changes 🛑

- `operator`: Fixes inability of the operator to reconcile in stateful set mode when the immutable field `volumeClaimTemplates` is changed. If such change is detected, the operator will recreate the stateful set. (#1491)

### 💡 Enhancements 💡

- `operator`: Bump OpenTelemetry .NET Automatic Instrumentation to 0.6.0 (#1538)
- `operator`: Bump Kubernetes golang dependencies to 1.26.x (#1385)
- `operator`: Build operator, target-allocator and opAMP bridge with golang 1.20. (#1566)

### 🧰 Bug fixes 🧰

- `Autoscaler`: Fix the issue where HPA fails to update when an additional metric is added to the spec. (#1439)
- `operator`: The args created for corev1.container object is not ordered and creates a situation where there is a diff detected during reconcile. Forces an ordered args. (#1460)
- `Autoscaler`: Fix the issue where HPA fails to update autoscaler behavior. (#1516)
- `operator`: Set `ServiceInternalTrafficPolicy`` to `Local` when using daemonset mode. (#1401)

### Components

- [OpenTelemetry Collector - v0.72.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.72.0)
- [OpenTelemetry Contrib - v0.72.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.72.0)
- [Java auto-instrumentation - v1.23.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.23.0)
- [.NET auto-instrumentation - v0.6.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.6.0)
- [Node.JS - v0.34.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.34.0)
- [Python - v0.36b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.36b0)

  0.71.0

---

### 🛑 Breaking changes 🛑

- `target allocator`: Updates versions of many dependencies, sets defaults for prometheus operator to work. The breaking change introduced is the new RBAC requirement for "endpointslices" in the "discovery.k8s.io" api group. (#1464)

### 🧰 Bug fixes 🧰

- `target allocator`: Properly handle all types of profiles in the pprof endpoint. Previously, some profiles where unavailable, leading to 404 response. (#1478)

  0.70.0

---

### 💡 Enhancements 💡

- `target allocator`: Save the scrape config response in the HTTP server upon relevant config change, instead of building it on every handler call. At the same time, this avoids data race when accessing the scrape configs map. (#1359)
- `target allocator`: Configure `gin` router to be used in release mode and do not use the default logging middleware which is noisy and not formatted properly. (#1352)
- `github action`: This PR adds github action for publishing the `Operator OpAMP Bridge` container image to Github Container Registry. (#1369)
- `operator`: Add `Operator-OpAMP-Bridge` version info to Operator (#1455)

### 🧰 Bug fixes 🧰

- `statsd-receiver`: Switched the protocol of statsd-receiver to UDP from TCP (#1476)

### Components

- [OpenTelemetry Collector - v0.70.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.70.0)
- [OpenTelemetry Contrib - v0.70.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.70.0)
- [Java auto-instrumentation - v1.23.0](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.23.0)
- [.NET auto-instrumentation - v0.5.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.5.0)
- [Node.JS - v0.34.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.34.0)
- [Python - v0.36b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.36b0)

  0.69.0

---

### 🚩 Deprecations 🚩

- `target allocator`: Replace deprecated `gorilla/mux` dependency with `gin` ([#1383](https://github.com/open-telemetry/opentelemetry-operator/pull/1383), [@matej-g](https://github.com/matej-g))

### 💡 Enhancements 💡

- `operator`: CRD defs for Apache HTTPD Autoinstrumentation ([#1305](https://github.com/open-telemetry/opentelemetry-operator/pull/1305), [@chrlic](https://github.com/chrlic))
- `operator`: Inject otelcol sidecar into any namespace ([#1395](https://github.com/open-telemetry/opentelemetry-operator/pull/1395), [@pavolloffay](https://github.com/pavolloffay))
- `operator`: Update bridge and allocator dependencies ([#1450](https://github.com/open-telemetry/opentelemetry-operator/pull/1450), [@jaronoff97](https://github.com/jaronoff97))
- `target allocator`: register pprof endpoints for allocator ([#1408](https://github.com/open-telemetry/opentelemetry-operator/pull/1408), [@seankhliao](https://github.com/seankhliao))
- `target allocator`: Addtl server unit tests ([#1357](https://github.com/open-telemetry/opentelemetry-operator/pull/1357), [@kristinapathak](https://github.com/kristinapathak))
- `target-allocator`: Use `gin` in release mode and without default logger middleware ([#1414](https://github.com/open-telemetry/opentelemetry-operator/pull/1414), [@matej-g](https://github.com/matej-g))
- `operator`: Update README.md document Kubernetes Operator Introduction ([#1440](https://github.com/open-telemetry/opentelemetry-operator/pull/1440), [@fengshunli](https://github.com/fengshunli))
- `operator`: Update package dependencies ([#1441](https://github.com/open-telemetry/opentelemetry-operator/pull/1441), [@fengshunli](https://github.com/fengshunli))

### 🧰 Bug fixes 🧰

- `operator`: Fix daemonset-features E2E test for OpenShift ([#1354](https://github.com/open-telemetry/opentelemetry-operator/pull/1354), [@iblancasa](https://github.com/iblancasa))
- `operator`: Fix E2E autoscale test for OpenShift ([#1365](https://github.com/open-telemetry/opentelemetry-operator/pull/1365), [@iblancasa](https://github.com/iblancasa))
- `target allocator`: Fix Target Allocator tests ([#1403](https://github.com/open-telemetry/opentelemetry-operator/pull/1403), [@jaronoff97](https://github.com/jaronoff97))

### Components

- [OpenTelemetry Collector - v0.69.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.69.0)
- [OpenTelemetry Contrib - v0.69.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.69.0)
- [Java auto-instrumentation - v1.22.1](https://github.com/open-telemetry/opentelemetry-java-instrumentation/releases/tag/v1.22.1)
- [.NET auto-instrumentation - v0.5.0](https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/tag/v0.5.0)
- [Node.JS - v0.34.0](https://github.com/open-telemetry/opentelemetry-js/releases/tag/experimental%2Fv0.34.0)
- [Python - v0.36b0](https://github.com/open-telemetry/opentelemetry-python-contrib/releases/tag/v0.36b0)

  0.68.0

---

### 🚩 Deprecations 🚩

- `HPA`: Move maxReplicas and minReplicas to AutoscalerSpec.([#1302](https://github.com/open-telemetry/opentelemetry-operator/pull/1302), [@moh-osman3](https://github.com/moh-osman3))

### 🚀 New components 🚀

- `Operator OpAMP Bridge`: Operator OpAMP Bridge Service. ([#1339](https://github.com/open-telemetry/opentelemetry-operator/pull/1339), [@jaronoff97](https://github.com/jaronoff97))

### 💡 Enhancements 💡

- `instrumentation/python`: Update default python exporters to use OTLP. ([#1328](https://github.com/open-telemetry/opentelemetry-operator/pull/1328), [@TylerHelmuth](https://github.com/TylerHelmuth))
- `target-allocator`: Change the github action to match the operator. ([#1347](https://github.com/open-telemetry/opentelemetry-operator/pull/1347), [@jaronoff97](https://github.com/jaronoff97))

### 🧰 Bug fixes 🧰

- `operator`: Missing resource from OpenShift Routes prevents them to be deployed in OpenShift clusters.([#1337](https://github.com/open-telemetry/opentelemetry-operator/pull/1337), [@iblancasa](https://github.com/iblancasa))
- `target allocator`: Refactor the target allocator build to not run it as root. ([#1345](https://github.com/open-telemetry/opentelemetry-operator/pull/1345), [@iblancasa](https://github.com/iblancasa))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.68.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.68.0)
- [OpenTelemetry Contrib - v0.68.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.68.0)

  0.67.0

---

### 🚀 New components 🚀

- Support openshift routes ([#1206](https://github.com/open-telemetry/opentelemetry-operator/pull/1206), [@frzifus](https://github.com/frzifus))
- Add TargetMemoryUtilization metric for AutoScaling ([#1223](https://github.com/open-telemetry/opentelemetry-operator/pull/1223), [@kevinearls](https://github.com/kevinearls))

### 💡 Enhancements 💡

- Update the javaagent version to 1.21.0 ([#1324](https://github.com/open-telemetry/opentelemetry-operator/pull/1324))
- Update default python exporters to use OTLP ([#1328](https://github.com/open-telemetry/opentelemetry-operator/pull/1328), [@TylerHelmuth](https://github.com/TylerHelmuth))
- Update default Node.JS instrumentation to 0.34.0 ([#1334](https://github.com/open-telemetry/opentelemetry-operator/pull/1334), [@mat-rumian](https://github.com/mat-rumian))
- Update default Python instrumentation to 0.36b0 ([#1333](https://github.com/open-telemetry/opentelemetry-operator/pull/1333), [@mat-rumian](https://github.com/mat-rumian))
- [HPA] Move maxReplicas and minReplicas to AutoscalerSpec ([#1333](https://github.com/open-telemetry/opentelemetry-operator/pull/1302), [@moh-osman3](https://github.com/moh-osman3))
- Memory improvements first pass ([#1293](https://github.com/open-telemetry/opentelemetry-operator/pull/1293), [@jaronoff97](https://github.com/jaronoff97))
- Add change handler to register callbacks ([#1292](https://github.com/open-telemetry/opentelemetry-operator/pull/1292), [@frzifus](https://github.com/frzifus))
- Ignore reconcile errors that occur because a pod is being terminated ([#1233](https://github.com/open-telemetry/opentelemetry-operator/pull/1233), [@kevinearls](https://github.com/kevinearls))
- remove unused onChange function from config ([#1290](https://github.com/open-telemetry/opentelemetry-operator/pull/1290), [@frzifus](https://github.com/frzifus))
- Remove default claims - fixes #1281 ([#1282](https://github.com/open-telemetry/opentelemetry-operator/pull/1282), [@ekarlso](https://github.com/ekarlso))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.67.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.67.0)
- [OpenTelemetry Contrib - v0.67.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.67.0)

  0.66.0

---

### 🚀 New components 🚀

- Add ingressClassName field to collector spec ([#1269](https://github.com/open-telemetry/opentelemetry-operator/pull/1269), [@avadhut123pisal](https://github.com/avadhut123pisal))
- Add secure ciphersuites for TLS config ([#1244](https://github.com/open-telemetry/opentelemetry-operator/pull/1244), [@kangsheng89](https://github.com/kangsheng89))
- Add Apache-httpd instrumentation v1.0 (part-1) ([#1236](https://github.com/open-telemetry/opentelemetry-operator/pull/1236), [@chrlic](https://github.com/chrlic))

### 💡 Enhancements 💡

- Update the javaagent version to 1.20.2 ([#1212](https://github.com/open-telemetry/opentelemetry-operator/pull/1270))
- Bump OTel .NET AutoInstrumentation to 0.5.0 ([#1276](https://github.com/open-telemetry/opentelemetry-operator/pull/1276), [@pellared](https://github.com/pellared))

### 🧰 Bug fixes 🧰

- Fix bug found when using relabel-config filterStrategy with serviceMonitors ([#1232](https://github.com/open-telemetry/opentelemetry-operator/pull/1232), [@moh-osman3](https://github.com/moh-osman3))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.66.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.66.0)
- [OpenTelemetry Contrib - v0.66.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.66.0)

  0.64.1

---

### 🚀 New components 🚀

- add headless label ([#1088](https://github.com/open-telemetry/opentelemetry-operator/pull/1088), [@kristinapathak](https://github.com/kristinapathak))
- Add new selector for pod and service monitor ([#1256](https://github.com/open-telemetry/opentelemetry-operator/pull/1256), [@jaronoff97](https://github.com/jaronoff97))
- [target-allocator] Add a pre-hook to the allocator to filter out dropped targets ([#1127](https://github.com/open-telemetry/opentelemetry-operator/pull/1127), [@moh-osman3](https://github.com/moh-osman3))
- [target-allocator] create new target package ([#1214](https://github.com/open-telemetry/opentelemetry-operator/pull/1214), [@moh-osman3](https://github.com/moh-osman3))

### 💡 Enhancements 💡

- Only create ServiceAccounts if existing ServiceAccount is not specified ([#1246](https://github.com/open-telemetry/opentelemetry-operator/pull/1246), [@csquire](https://github.com/csquire))
- feat(otel-allocator): use type for AllocationStrategy ([#1220](https://github.com/open-telemetry/opentelemetry-operator/pull/1220), [@secustor](https://github.com/secustor))
- fix min tls setting for webhook server (#1225) ([#1230](https://github.com/open-telemetry/opentelemetry-operator/pull/1230), [@kangsheng89](https://github.com/kangsheng89))
- Bump OTel python versions to 1.14.0 and 0.35b0 ([#1227](https://github.com/open-telemetry/opentelemetry-operator/pull/1227), [@vainikkaj](https://github.com/vainikkaj))
- Trim unnecessary otelcol operator verbs ([#1222](https://github.com/open-telemetry/opentelemetry-operator/pull/1222), [@Allex1](https://github.com/Allex1))
- decrease autoscaling version detection log verbosity ([#1212](https://github.com/open-telemetry/opentelemetry-operator/pull/1212), [@frzifus](https://github.com/frzifus))

### 🧰 Bug fixes 🧰

- None

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.64.1](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.64.1)
- [OpenTelemetry Contrib - v0.64.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.64.0)
- [OpenTelemetry Collector - v0.64.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.64.0)

  0.63.1

---

### 🚀 New components 🚀

- None

### 💡 Enhancements 💡

- None

### 🧰 Bug fixes 🧰

- None

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.63.1](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.63.1)
- [OpenTelemetry Contrib - v0.63.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.63.1)
- [OpenTelemetry Collector - v0.63.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.63.0)
- [OpenTelemetry Contrib - v0.63.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.63.0)

  0.62.1

---

### 🚀 New components 🚀

- Adds support of affinity in collector spec ([#1204](https://github.com/open-telemetry/opentelemetry-operator/pull/1204), [@avadhut123pisal](https://github.com/avadhut123pisal))

### 💡 Enhancements 💡

- Make logging easier to configure ([#1193](https://github.com/open-telemetry/opentelemetry-operator/pull/1193), [@pavolloffay](https://github.com/pavolloffay))
- Using immutable labels as service selectors ([#1152](https://github.com/open-telemetry/opentelemetry-operator/pull/1152), [@angelokurtis](https://github.com/angelokurtis))
- Avoid OOM of the operator ([#1194](https://github.com/open-telemetry/opentelemetry-operator/pull/1194), [@pavolloffay](https://github.com/pavolloffay))
- Update the javaagent version to 1.19.1 ([#1188](https://github.com/open-telemetry/opentelemetry-operator/pull/1188), [@opentelemetrybot](https://github.com/opentelemetrybot))
- Bump OTel .NET AutoInstrumentation to 0.4.0-beta.1 ([#1209](https://github.com/open-telemetry/opentelemetry-operator/pull/1209), [@pellared](https://github.com/pellared))
- Skip .NET auto-instrumentation if OTEL_DOTNET_AUTO_HOME env var is already set ([#1177](https://github.com/open-telemetry/opentelemetry-operator/pull/1177), [@avadhut123pisal](https://github.com/avadhut123pisal))

### 🧰 Bug fixes 🧰

- Fix panic if maxreplicas is set but autoscale is not defined in the CR ([#1201](https://github.com/open-telemetry/opentelemetry-operator/pull/1201), [@kevinearls](https://github.com/kevinearls))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.62.1](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.62.1)
- [OpenTelemetry Contrib - v0.62.1](https://github.com/open-telemetry/opentelemetry-collector-releases/releases/tag/v0.62.1)
- [OpenTelemetry Collector - v0.62.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.62.0)
- [OpenTelemetry Contrib - v0.62.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.62.0)

  0.61.0

---

#### :x: Breaking Changes :x:

- Jaeger receiver no longer supports remote sampling. To be able to perform an update, it must be deactivated or replaced by a configuration of the [jaegerremotesampling](https://github.com/open-telemetry/opentelemetry-collector-contrib/tree/v0.61.0/extension/jaegerremotesampling) extension. It is **important** that the `jaegerremotesampling` extension and the `jaegerreceiver` do not use the same port. To increase the collector version afterwards, the update must be triggered again by restarting the operator. Alternatively, the `OpenTelemetryCollector` CRD can be re-created. ([otel-contrib#14707](https://github.com/open-telemetry/opentelemetry-collector-contrib/issues/14707))

### 🚀 New components 🚀

- [HPA] Add targetCPUUtilization field to collector config ([#1066](https://github.com/open-telemetry/opentelemetry-operator/pull/1066), [@moh-osman3](https://github.com/moh-osman3))
- Extend otelcol crd with minimalistic ingress options ([#1128](https://github.com/open-telemetry/opentelemetry-operator/pull/1128), [@frzifus](https://github.com/frzifus))
- Reconcile otel collector on given context ([#1144](https://github.com/open-telemetry/opentelemetry-operator/pull/1144), [@frzifus](https://github.com/frzifus))
- Expose container ports on the collector pod ([#1070](https://github.com/open-telemetry/opentelemetry-operator/pull/1070), [@kristinapathak](https://github.com/kristinapathak))
- Add scrape configs endpoint ([#1124](https://github.com/open-telemetry/opentelemetry-operator/pull/1124), [@jaronoff97](https://github.com/jaronoff97))
- Add local arm build ([#1157](https://github.com/open-telemetry/opentelemetry-operator/pull/1157), [@Efrat19](https://github.com/Efrat19))
- [HPA] Add targetCPUUtilization field to collector config ([#1066](https://github.com/open-telemetry/opentelemetry-operator/pull/1066), [@moh-osman3](https://github.com/moh-osman3))

### 💡 Enhancements 💡

- Validate all env. vars. before starting injecting env. vars ([#1141](https://github.com/open-telemetry/opentelemetry-operator/pull/1141), [@avadhut123pisal](https://github.com/avadhut123pisal))
- Update routine for migration of jaeger remote sampling in version 0.61.0 ([#1116](https://github.com/open-telemetry/opentelemetry-operator/pull/1116), [@frzifus](https://github.com/frzifus))
- Allow version before 0.52 to upgrade ([#1126](https://github.com/open-telemetry/opentelemetry-operator/pull/1126), [@pureklkl](https://github.com/pureklkl))
- Set OTEL_METRICS_EXPORTER to none to prevent using the default value ([#1149](https://github.com/open-telemetry/opentelemetry-operator/pull/1149), [@aabmass](https://github.com/aabmass))
- Change app image and context propagator b3 to b3multi in .Net e2e test case ([#1151](https://github.com/open-telemetry/opentelemetry-operator/pull/1151), [@avadhut123pisal](https://github.com/avadhut123pisal))
- Adds deepcopy missing implementation for TargetCPUUtilization field of AutoscalerSpec ([#1138](https://github.com/open-telemetry/opentelemetry-operator/pull/1138), [@avadhut123pisal](https://github.com/avadhut123pisal))
- Bump default python image version ([#1150](https://github.com/open-telemetry/opentelemetry-operator/pull/1150), [@aabmass](https://github.com/aabmass))
- Bump OTel python versions to 1.13.0 and 0.34b0 ([#1147](https://github.com/open-telemetry/opentelemetry-operator/pull/1147), [@aabmass](https://github.com/aabmass)
- Change error logs to info for building container ([#1146](https://github.com/open-telemetry/opentelemetry-operator/pull/1146), [@kristinapathak](https://github.com/kristinapathak))
- Add missing nil checks in collector validating webhook ([#1136](https://github.com/open-telemetry/opentelemetry-operator/pull/1136), [@kristinapathak](https://github.com/kristinapathak))
- Fix lint issues in target allocator ([#1090](https://github.com/open-telemetry/opentelemetry-operator/pull/1090), [@kristinapathak](https://github.com/kristinapathak))

### 🧰 Bug fixes 🧰

- Fix generated deepcopy file changes check ([#1154](https://github.com/open-telemetry/opentelemetry-operator/pull/1154), [@pavolloffay](https://github.com/pavolloffay))
- Fix Target Allocator builds by using versions.txt ([#1140](https://github.com/open-telemetry/opentelemetry-operator/pull/1140), [@jaronoff97](https://github.com/jaronoff97))
- Add missing entry to 0.60.0 changelog ([#1102](https://github.com/open-telemetry/opentelemetry-operator/pull/1102), [@pavolloffay](https://github.com/pavolloffay))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.61.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.61.0)
- [OpenTelemetry Contrib - v0.61.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.61.0)

  0.60.0

---

### 🚀 New components 🚀

- .NET - enable bytecode instrumentation ([#1081](https://github.com/open-telemetry/opentelemetry-operator/pull/1081), [@Kielek](https://github.com/Kielek))
- Added consistent hashing strategy for target allocation ([#1087](https://github.com/open-telemetry/opentelemetry-operator/pull/1087), [@jaronoff97](https://github.com/jaronoff97))
- Introduce ability to specify strategies for target allocation ([#1079](https://github.com/open-telemetry/opentelemetry-operator/pull/1079), [@jaronoff97](https://github.com/jaronoff97))

### 💡 Enhancements 💡

- Expose Horizontal Pod Autoscaler Behavior and add hpa scaledown test ([#1077](https://github.com/open-telemetry/opentelemetry-operator/pull/1077), [@kevinearls](https://github.com/kevinearls))
- Utilize .NET AutoInstrumentation docker image v.0.3.1-beta.1 ([#1091](https://github.com/open-telemetry/opentelemetry-operator/pull/1091), [@Kielek](https://github.com/Kielek))
- Update the javaagent version to 1.18.0 ([#1096](https://github.com/open-telemetry/opentelemetry-operator/pull/1096), [@opentelemetrybot](https://github.com/opentelemetrybot))
- Update GetAllTargetsByCollectorAndJob to use TargetItem hash ([#1086](https://github.com/open-telemetry/opentelemetry-operator/pull/1086), [@kelseyma](https://github.com/kelseyma))
- Upgrade kind images and add testing for Kubernetes 1.25 ([#1078](https://github.com/open-telemetry/opentelemetry-operator/pull/1078), [@iblancasa](https://github.com/iblancasa))
- Bump .NET OTel AutoInstrumentation to 0.3.1-beta.1 ([#1085](https://github.com/open-telemetry/opentelemetry-operator/pull/1085), [@Kielek](https://github.com/Kielek))
- Make sure we return the right version when autoscaling v2 is found ([#1075](https://github.com/open-telemetry/opentelemetry-operator/pull/1075), [@kevinearls](https://github.com/kevinearls))
- Add retry loop for client.get of replicaset as that sometimes fails ([#1072](https://github.com/open-telemetry/opentelemetry-operator/pull/1072), [@kevinearls](https://github.com/kevinearls))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.60.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.60.0)
- [OpenTelemetry Contrib - v0.60.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.60.0)

  0.59.0

---

### 💡 Enhancements 💡

- Change log message to V(2), be sure to pass strings so it doesn't panic ([#1069](https://github.com/open-telemetry/opentelemetry-operator/pull/1069), [@kevinearls](https://github.com/kevinearls))
- Use golang 1.19 ([#1021](https://github.com/open-telemetry/opentelemetry-operator/pull/1021), [@pavolloffay](https://github.com/pavolloffay))
- Bump k8s API to 0.25.0 ([#1067](https://github.com/open-telemetry/opentelemetry-operator/pull/1067), [@pavolloffay](https://github.com/pavolloffay))
- Bump python auto instrumentation version to 1.12&0.33b0 ([#1063](https://github.com/open-telemetry/opentelemetry-operator/pull/1063), [@srikanthccv](https://github.com/srikanthccv))
- Bump .NET OTel AutoInstrumentation to 0.3.0-beta.1 - adjustment ([#1056](https://github.com/open-telemetry/opentelemetry-operator/pull/1056), [@Kielek](https://github.com/Kielek))
- Bump .NET OTel AutoInstrumentation to 0.3.0-beta.1 ([#1057](https://github.com/open-telemetry/opentelemetry-operator/pull/1057), [@Kielek](https://github.com/Kielek))
- Upgrade operator-sdk to 1.23.0 ([#1055](https://github.com/open-telemetry/opentelemetry-operator/pull/1055), [@iblancasa](https://github.com/iblancasa))

### 🧰 Bug fixes 🧰

- adds dotnet-auto-instrumentation image version env variable to the operator publish workflow ([#1060](https://github.com/open-telemetry/opentelemetry-operator/pull/1060), [@avadhut123pisal](https://github.com/avadhut123pisal))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.59.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.59.0)
- [OpenTelemetry Contrib - v0.59.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.59.0)

  0.58.0

---

### 🧰 Bug fixes 🧰

- Fix unnecessary and incorrect reallocation ([#1041](https://github.com/open-telemetry/opentelemetry-operator/pull/1041), [@jaronoff97](https://github.com/jaronoff97))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.58.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.58.0)
- [OpenTelemetry Contrib - v0.58.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.58.0)

  0.57.2

---

### 🚀 New components 🚀

- Support .NET auto-instrumentation ([#976](https://github.com/open-telemetry/opentelemetry-operator/pull/976), [@avadhut123pisal](https://github.com/avadhut123pisal))
- Enable instrumentation injecting only core SDK config ([#1000](https://github.com/open-telemetry/opentelemetry-operator/pull/1000), [@bilbof](https://github.com/bilbof))
- Instrument TA with prometheus ([#1030](https://github.com/open-telemetry/opentelemetry-operator/pull/1030), [@jaronoff97](https://github.com/jaronoff97))

### 💡 Enhancements 💡

- Protect allocator maps behind mutex, create getter funcs for them ([#1040](https://github.com/open-telemetry/opentelemetry-operator/pull/1040), [@kristinapathak](https://github.com/kristinapathak))
- Simultaneously support versions v2 and v2beta2 of Autoscaling ([#1014](https://github.com/open-telemetry/opentelemetry-operator/pull/1014), [@kevinearls](https://github.com/kevinearls))
- Update the target allocator on any manifest change ([#1027](https://github.com/open-telemetry/opentelemetry-operator/pull/1027), [@jaronoff97](https://github.com/jaronoff97))
- chore(nodejs): update versions.txt to 0.31.0 ([#1015](https://github.com/open-telemetry/opentelemetry-operator/pull/1015), [@mat-rumian](https://github.com/mat-rumian))
- chore(nodejs): update to 0.31.0 ([#955](https://github.com/open-telemetry/opentelemetry-operator/pull/955), [@mat-rumian](https://github.com/mat-rumian))
- chore(operator): update python inst to 0.32b0 ([#1012](https://github.com/open-telemetry/opentelemetry-operator/pull/1012), [@ianmcnally](https://github.com/ianmcnally))
- Sort order of ports returned to fix flaky tests ([#1003](https://github.com/open-telemetry/opentelemetry-operator/pull/1003), [@kevinearls](https://github.com/kevinearls))

### 🧰 Bug fixes 🧰

- Resolve bug where TA doesn't allocate all targets ([#1039](https://github.com/open-telemetry/opentelemetry-operator/pull/1039), [@jaronoff97](https://github.com/jaronoff97))
- Fix the issue that target-level metadata labels were missing (#948) ([#949](https://github.com/open-telemetry/opentelemetry-operator/pull/949), [@CoderPoet](https://github.com/CoderPoet))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.57.2](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.57.2)
- [OpenTelemetry Contrib - v0.57.2](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.57.2)

  0.56.0

---

### 💡 Enhancements 💡

- Upgrade operator-sdk ([#982](https://github.com/open-telemetry/opentelemetry-operator/pull/982), [@yuriolisa](https://github.com/yuriolisa))
- build and push dotnet-auto-instrumentation image ([#989](https://github.com/open-telemetry/opentelemetry-operator/pull/989), [@avadhut123pisal](https://github.com/avadhut123pisal)
- Change Horizontal Pod Autoscaler to scale on OpenTelemetry Collector … ([#984](https://github.com/open-telemetry/opentelemetry-operator/pull/984), [@kevinearls](https://github.com/kevinearls))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.56.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.56.0)
- [OpenTelemetry Contrib - v0.56.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.56.0)

  0.55.0

---

### 🧰 Bug fixes 🧰

- Fixing monitor configuration ([#966](https://github.com/open-telemetry/opentelemetry-operator/pull/966), [@yuriolisa](https://github.com/yuriolisa))
- Fix Pod Mutation loop ([#953](https://github.com/open-telemetry/opentelemetry-operator/pull/953), [@mat-rumian](https://github.com/mat-rumian))
- Fix the issue that the number of target-allocator replicas ([#951](https://github.com/open-telemetry/opentelemetry-operator/pull/951), [@CoderPoet](https://github.com/CoderPoet))

### 💡 Enhancements 💡

- Update Python auto-instrumentation 0.32b0 ([#961](https://github.com/open-telemetry/opentelemetry-operator/pull/961), [@mat-rumian](https://github.com/mat-rumian))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.55.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.55.0)
- [OpenTelemetry Contrib - v0.55.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.55.0)

  0.54.0

---

### 🧰 Bug fixes 🧰

- Fix parameter encoding issue ([#930](https://github.com/open-telemetry/opentelemetry-operator/pull/930), [@jaronoff97](https://github.com/jaronoff97))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.54.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.54.0)
- [OpenTelemetry Contrib - v0.54.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.54.0)

  0.53.0

---

### 💡 Enhancements 💡

- Print TA pod logs in e2e smoke test ([#920](https://github.com/open-telemetry/opentelemetry-operator/pull/920), [@pavolloffay](https://github.com/pavolloffay))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.53.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.53.0)
- [OpenTelemetry Contrib - v0.53.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.53.0)

  0.52.0

---

### 🚀 New components 🚀

- Add creation of ServiceAccount to the Target Allocator ([#836](https://github.com/open-telemetry/opentelemetry-operator/pull/836), [@jaronoff97](https://github.com/jaronoff97))
- Cross namespace instrumentation ([#889](https://github.com/open-telemetry/opentelemetry-operator/pull/889), [@tKe](https://github.com/tKe))
- Added extra cli flag webhook-port ([#899](https://github.com/open-telemetry/opentelemetry-operator/pull/899), [@abelperezok](https://github.com/abelperezok))

### 💡 Enhancements 💡

- Add cert manager 1.8.0 ([#905](https://github.com/open-telemetry/opentelemetry-operator/pull/905), [@yuriolisa](https://github.com/yuriolisa))
- updated module name and imports ([#910](https://github.com/open-telemetry/opentelemetry-operator/pull/910), [@evanli02](https://github.com/evanli02))

### 🧰 Bug fixes 🧰

- Fix docker multiarch build for operator ([#882](https://github.com/open-telemetry/opentelemetry-operator/pull/882), [@pavolloffay](https://github.com/pavolloffay))
- avoid non static labels in workload objects selector ([#849](https://github.com/open-telemetry/opentelemetry-operator/pull/849), [@DWonMtl](https://github.com/DWonMtl))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.52.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.52.0)
- [OpenTelemetry Contrib - v0.52.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.52.0)

  0.51.0

---

### 🚀 New components 🚀

- Choose target container injection with annotation ([#689](https://github.com/open-telemetry/opentelemetry-operator/pull/689), [@fscellos](https://github.com/fscellos))
- Fix K8s attributes values in OTEL_RESOURCE_ATTRIBUTES env var ([#864](https://github.com/open-telemetry/opentelemetry-operator/pull/864), [@mat-rumian](https://github.com/mat-rumian))

### 💡 Enhancements 💡

- Update Python auto-instrumentation versions.txt ([#867](https://github.com/open-telemetry/opentelemetry-operator/pull/867), [@mat-rumian](https://github.com/mat-rumian))
- Update Python instrumentation to 0.30b1 ([#860](https://github.com/open-telemetry/opentelemetry-operator/pull/860), [@mat-rumian](https://github.com/mat-rumian))
- Fix changelog formatting ([#863](https://github.com/open-telemetry/opentelemetry-operator/pull/863), [@pavolloffay](https://github.com/pavolloffay))

### 🧰 Bug fixes 🧰

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.51.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.51.0)
- [OpenTelemetry Contrib - v0.51.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.51.0)

  0.50.0

---

### 🚀 New components 🚀

- Add resource attributes to collector sidecar ([#832](https://github.com/open-telemetry/opentelemetry-operator/pull/832), [@rubenvp8510](https://github.com/rubenvp8510))
- Create serving certs for headless services on OpenShift (#818) ([#824](https://github.com/open-telemetry/opentelemetry-operator/pull/824), [@rkukura](https://github.com/rkukura))
- [targetallocator] PrometheusOperator CRD MVC ([#653](https://github.com/open-telemetry/opentelemetry-operator/pull/653), [@secustor](https://github.com/secustor))

### 💡 Enhancements 💡

- Set replicas to MaxReplicas if HPA is enabled ([#833](https://github.com/open-telemetry/opentelemetry-operator/pull/833), [@binjip978](https://github.com/binjip978))
- Update sidecar example in README ([#837](https://github.com/open-telemetry/opentelemetry-operator/pull/837), [@erichsueh3](https://github.com/erichsueh3))

### 🧰 Bug fixes 🧰

- Fix Default Image Annotations ([#842](https://github.com/open-telemetry/opentelemetry-operator/pull/842), [@goatsthatcode](https://github.com/goatsthatcode))
- Do not block pod creating on internal error in webhook ([#811](https://github.com/open-telemetry/opentelemetry-operator/pull/811), [@pavolloffay](https://github.com/pavolloffay))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.50.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.50.0)
- [OpenTelemetry Contrib - v0.50.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.50.0)

  0.49.0

---

### 🚀 New components 🚀

- Including new label ([#797](https://github.com/open-telemetry/opentelemetry-operator/pull/797), [@yuriolisa](https://github.com/yuriolisa))
- Add scale subresource status to the OpenTelemetryCollector CRD status ([#785](https://github.com/open-telemetry/opentelemetry-operator/pull/785), [@secat](https://github.com/secat))

### 💡 Enhancements 💡

- Set replicas to default value ([#814](https://github.com/open-telemetry/opentelemetry-operator/pull/814), [@pavolloffay](https://github.com/pavolloffay))
- Use golang 1.18 ([#786](https://github.com/open-telemetry/opentelemetry-operator/pull/786), [@pavolloffay](https://github.com/pavolloffay))
- Support nodeSelector field for non-sidecar collectors ([#789](https://github.com/open-telemetry/opentelemetry-operator/pull/789), [@jutley](https://github.com/jutley))
- Fix Missing parameter on labels function ([#809](https://github.com/open-telemetry/opentelemetry-operator/pull/809), [@yuriolisa](https://github.com/yuriolisa))

### 🧰 Bug fixes 🧰

- Check exposed svc ports ([#778](https://github.com/open-telemetry/opentelemetry-operator/pull/778), [@yuriolisa](https://github.com/yuriolisa))
- Fix panic when spec.replicas is nil ([#798](https://github.com/open-telemetry/opentelemetry-operator/pull/798), [@wei840222](https://github.com/wei840222))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.49.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.49.0)
- [OpenTelemetry Contrib - v0.49.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.49.0)

  0.48.0

---

- Bumped OpenTelemetry Collector to v0.48.0
- Filter out unneeded labels ([#606](https://github.com/open-telemetry/opentelemetry-operator/pull/606), [@ekarlso](https://github.com/ekarlso))
- add labels in order to make selectors unique ([#796](https://github.com/open-telemetry/opentelemetry-operator/pull/796), [@davidkarlsen](https://github.com/davidkarlsen))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.48.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.48.0)
- [OpenTelemetry Contrib - v0.48.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.48.0)

  0.47.0

---

- Bumped OpenTelemetry Collector to v0.47.0
- doc: customized auto-instrumentation ([#762](https://github.com/open-telemetry/opentelemetry-operator/pull/762), [@cuichenli](https://github.com/cuichenli))
- Remove v prefix from the container image version/tag ([#771](https://github.com/open-telemetry/opentelemetry-operator/pull/771), [@pavolloffay](https://github.com/pavolloffay))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.47.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.47.0)
- [OpenTelemetry Contrib - v0.47.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.47.0)

  0.46.0

---

- Bumped OpenTelemetry Collector to v0.46.0
- add autoscale option to enable support for Horizontal Pod Autoscaling ([#746](https://github.com/open-telemetry/opentelemetry-operator/pull/746), [@binjip978](https://github.com/binjip978))
- chore(nodejs): bump auto-instrumentations ([#763](https://github.com/open-telemetry/opentelemetry-operator/pull/763), [@mat-rumian](https://github.com/mat-rumian))
- Make operator more resiliant to etcd defrag activity ([#742](https://github.com/open-telemetry/opentelemetry-operator/pull/742), [@pavolloffay](https://github.com/pavolloffay))

#### OpenTelemetry Collector and Contrib

- [OpenTelemetry Collector - v0.46.0](https://github.com/open-telemetry/opentelemetry-collector/releases/tag/v0.46.0)
- [OpenTelemetry Contrib - v0.46.0](https://github.com/open-telemetry/opentelemetry-collector-contrib/releases/tag/v0.46.0)

  0.45.0

---

- Bumped OpenTelemetry Collector to v0.45.0
- Match pod `dnsPolicy` to `hostNetwork` config ([#691](https://github.com/open-telemetry/opentelemetry-operator/pull/691), [@gai6948](https://github.com/gai6948))
- Change container image USER to UID ([#738](https://github.com/open-telemetry/opentelemetry-operator/pull/738), [@kraman](https://github.com/kraman))
- Use OTEL collector image from GHCR ([#732](https://github.com/open-telemetry/opentelemetry-operator/pull/732), [@pavolloffay](https://github.com/pavolloffay))

  0.44.0

---

- Bumped OpenTelemetry Collector to v0.44.0
- Deprecate otelcol status messages ([#733](https://github.com/open-telemetry/opentelemetry-operator/pull/733), [@pavolloffay](https://github.com/pavolloffay))
- Make sure correct version of operator-sdk is always used ([#728](https://github.com/open-telemetry/opentelemetry-operator/pull/728), [@pavolloffay](https://github.com/pavolloffay))
- Storing upgrade status into events ([#707](https://github.com/open-telemetry/opentelemetry-operator/pull/707), [@yuriolisa](https://github.com/yuriolisa))
- Bump default java auto-instrumentation version to `1.11.1` ([#731](https://github.com/open-telemetry/opentelemetry-operator/pull/731), [@pavolloffay](https://github.com/pavolloffay))
- Add status fields for instrumentation kind ([#717](https://github.com/open-telemetry/opentelemetry-operator/pull/717), [@frzifus](https://github.com/frzifus))
- Add appProtocol for otlp and jaeger receiver parsers ([#704](https://github.com/open-telemetry/opentelemetry-operator/pull/704), [@binjip978](https://github.com/binjip978))
- Add SPLUNK\_ env prefix support to Instrumentation kind ([#709](https://github.com/open-telemetry/opentelemetry-operator/pull/709), [@elvis-cai](https://github.com/elvis-cai))
- Fix logger in instrumentation webhook ([#698](https://github.com/open-telemetry/opentelemetry-operator/pull/698), [@pavolloffay](https://github.com/pavolloffay))

  0.43.0

---

- Bumped OpenTelemetry Collector to v0.43.0
- Upgrade to 0.43.0 will move the metrics CLI arguments into the config, in response to ([#680](https://github.com/open-telemetry/opentelemetry-operator/pull/680), [@yuriolisa](https://github.com/yuriolisa))
- Add unique label and selector for operator objects ([#697](https://github.com/open-telemetry/opentelemetry-operator/pull/697), [@pavolloffay](https://github.com/pavolloffay))
- Bump operator-sdk to 1.17 ([#692](https://github.com/open-telemetry/opentelemetry-operator/pull/692), [@pavolloffay](https://github.com/pavolloffay))
- Update java instrumentation to 1.10.1 ([#688](https://github.com/open-telemetry/opentelemetry-operator/pull/688), [@anuraaga](https://github.com/anuraaga))
- Update nodejs instrumentation to 0.27.0 ([#687](https://github.com/open-telemetry/opentelemetry-operator/pull/687), [@anuraaga](https://github.com/anuraaga))
- Update python instrumentation to 0.28b1 ([#686](https://github.com/open-telemetry/opentelemetry-operator/pull/686), [@anuraaga](https://github.com/anuraaga))
- Add b3, jaeger, ottrace propagators to python instrumentation ([#684](https://github.com/open-telemetry/opentelemetry-operator/pull/684), [@anuraaga](https://github.com/anuraaga))
- Add env support to instrumentation kind ([#674](https://github.com/open-telemetry/opentelemetry-operator/pull/674), [@Duncan-tree-zhou](https://github.com/Duncan-tree-zhou))
- Fix collector config update ([#670](https://github.com/open-telemetry/opentelemetry-operator/pull/670), [@mcariapas](https://github.com/mcariapas))

  0.42.0

---

- Bumped OpenTelemetry Collector to v0.42.0
- Parse flags before using them in config ([#662](https://github.com/open-telemetry/opentelemetry-operator/pull/662), [@rubenvp8510](https://github.com/rubenvp8510))
- Fix port derivation ([#651](https://github.com/open-telemetry/opentelemetry-operator/pull/651), [@yuriolisa](https://github.com/yuriolisa))
- Remove publishing operator image to quay.io ([#661](https://github.com/open-telemetry/opentelemetry-operator/pull/661), [@pavolloffay](https://github.com/pavolloffay))
- Use target allocator from GHCR ([#660](https://github.com/open-telemetry/opentelemetry-operator/pull/660), [@pavolloffay](https://github.com/pavolloffay))

  0.41.1

---

- Add support for nodejs and python image defaulting and upgrade ([#607](https://github.com/open-telemetry/opentelemetry-operator/pull/607), [@pavolloffay](https://github.com/pavolloffay))
- Bugfix for `kubeletstats` receiver operator is exposing the service port, ignore port exposition as it is a scraper ([#558](https://github.com/open-telemetry/opentelemetry-operator/pull/558), [@mritunjaysharma394](https://github.com/mritunjaysharma394))

  0.41.0

---

- Bumped OpenTelemetry Collector to v0.41.0
- Support `OpenTelemetryCollector.Spec.UpgradeStrategy` with allowable values: automatic, none ([#620](https://github.com/open-telemetry/opentelemetry-operator/pull/620), [@adriankostrubiak-tomtom](https://github.com/adriankostrubiak-tomtom))
- Limit names and labels to 63 characters ([#609](https://github.com/open-telemetry/opentelemetry-operator/pull/609), [@mmatache](https://github.com/mmatache))
- Support `healthz` and `readyz` probes to controller manager ([#603](https://github.com/open-telemetry/opentelemetry-operator/pull/603), [@adriankostrubiak-tomtom](https://github.com/adriankostrubiak-tomtom))

  0.40.0

---

- Bumped OpenTelemetry Collector to v0.40.0
- Support K8s liveness probe to otel collector, if health_check extension is defined in otel collector config ([#574](https://github.com/open-telemetry/opentelemetry-operator/pull/574))

  0.39.0

---

- Bumped OpenTelemetry Collector to v0.39.0
- Upgrade path for Instrumentation kind ([#548](https://github.com/open-telemetry/opentelemetry-operator/pull/548))
- Auto-instrumentation support for python ([#532](https://github.com/open-telemetry/opentelemetry-operator/pull/532))
- Support for `PodSecurityContext` in OpenTelemetry collector ([#469](https://github.com/open-telemetry/opentelemetry-operator/pull/469))
- Java auto-instrumentation support is bumped to `1.7.2` ([#549](https://github.com/open-telemetry/opentelemetry-operator/pull/549))
- Auto-instrumentation support for nodejs ([#507](https://github.com/open-telemetry/opentelemetry-operator/pull/507))
- Sampler configuration support in instrumentation kind ([#514](https://github.com/open-telemetry/opentelemetry-operator/pull/514))

  0.38.0

---

- Bumped OpenTelemetry Collector to v0.38.0
- Initial support for auto-instrumentation at the moment supported only for Java ([#464](https://github.com/open-telemetry/opentelemetry-operator/pull/464), [@pavolloffay](https://github.com/pavolloffay))

  0.37.1

---

- Bumped OpenTelemetry Collector to v0.37.1

  0.37.0

---

- Bumped OpenTelemetry Collector to v0.37.0

  0.36.0

---

- Bumped OpenTelemetry Collector to v0.36.0
- Add `envFrom` to collector spec ([#419](https://github.com/open-telemetry/opentelemetry-operator/pull/419), [@ctison](https://github.com/ctison))
- Allow changing Pod annotations using `podAnnotations` ([#451](https://github.com/open-telemetry/opentelemetry-operator/pull/451), [@indrekj](https://github.com/indrekj))

  0.35.0

---

- Bumped OpenTelemetry Collector to v0.35.0
- Target Allocator implementation (Part 3 - OTEL Operator Enhancements) ([#389](https://github.com/open-telemetry/opentelemetry-operator/pull/389), @Raul9595)
- Target Allocator implementation (Part 2 - OTEL Operator Enhancements) ([#354](https://github.com/open-telemetry/opentelemetry-operator/pull/354), [@alexperez52](https://github.com/alexperez52))

  0.34.0

---

- Bumped OpenTelemetry Collector to v0.34.0
- Add AWS xray receiver ([#421](https://github.com/open-telemetry/opentelemetry-operator/pull/421), [@VineethReddy02](https://github.com/VineethReddy02))
- Add syslog, tcplog and udplog receivers ([#425](https://github.com/open-telemetry/opentelemetry-operator/pull/425), [@VineethReddy02](https://github.com/VineethReddy02))
- Add splunk hec receiver ([#422](https://github.com/open-telemetry/opentelemetry-operator/pull/422), [@VineethReddy02](https://github.com/VineethReddy02))
- Add influxdb receiver ([#423](https://github.com/open-telemetry/opentelemetry-operator/pull/423), [@VineethReddy02](https://github.com/VineethReddy02))
- Added imagePullPolicy option to CRD ([#413](https://github.com/open-telemetry/opentelemetry-operator/pull/413), [@mmatache](https://github.com/mmatache))

  0.33.0 (2021-08-20)

---

- Bumped OpenTelemetry Collector to v0.33.0
- Add statsd receiver ([#364](https://github.com/open-telemetry/opentelemetry-operator/pull/364), [@VineethReddy02](https://github.com/VineethReddy02))
- Allow running daemonset in hostNetwork mode ([#393](https://github.com/open-telemetry/opentelemetry-operator/pull/393), [@owais](https://github.com/owais))
- Target Allocator implementation (Part 1 - OTEL Operator Enhancements) ([#351](https://github.com/open-telemetry/opentelemetry-operator/pull/351), @)
- Change the default port for OTLP HTTP ([#373](https://github.com/open-telemetry/opentelemetry-operator/pull/373), [@joaopgrassi](https://github.com/joaopgrassi))
- Add Kubernetes 1.22 to the test matrix ([#382](https://github.com/open-telemetry/opentelemetry-operator/pull/382), [@jpkrohling](https://github.com/jpkrohling))
- Add `protocol: TCP` value under `ports` key to avoid the known limitation for Kubernetes 1.19 ([#372](https://github.com/open-telemetry/opentelemetry-operator/pull/372), [@Saber-W](https://github.com/Saber-W))
- Add fluentforward receiver ([#367](https://github.com/open-telemetry/opentelemetry-operator/pull/367), [@VineethReddy02](https://github.com/VineethReddy02))

  0.32.0

---

- We skipped this release.

  0.31.0 (2021-07-29)

---

- Bumped OpenTelemetry Collector to v0.31.0

  0.30.0 (2021-07-15)

---

- Bumped OpenTelemetry Collector to v0.30.0
- Container Security Context ([#332](https://github.com/open-telemetry/opentelemetry-operator/pull/332), [@owais](https://github.com/owais))

  0.29.0 (2021-06-25)

---

- Bumped OpenTelemetry Collector to v0.29.0
- Add delete webhook ([#313](https://github.com/open-telemetry/opentelemetry-operator/pull/313), [@VineethReddy02](https://github.com/VineethReddy02))

  0.28.0 (2021-06-12)

---

- Bumped OpenTelemetry Collector to v0.28.0
- Tolerations support in OpenTelemetryCollector CRD ([#302](https://github.com/open-telemetry/opentelemetry-operator/pull/302), [@VineethReddy02](https://github.com/VineethReddy02))
- Copy desired service ports when reconciling ([#299](https://github.com/open-telemetry/opentelemetry-operator/pull/299), [@thib92](https://github.com/thib92))
- Remove the OTLP receiver legacy gRPC port(55680) references ([#293](https://github.com/open-telemetry/opentelemetry-operator/pull/293), [@mxiamxia](https://github.com/mxiamxia))

  0.27.0 (2021-05-20)

---

- Bumped OpenTelemetry Collector to v0.27.0

  0.26.0 (2021-05-12)

---

- Bumped OpenTelemetry Collector to v0.26.0

  0.25.0 (2021-05-06)

---

- Bumped OpenTelemetry Collector to v0.25.0

  0.24.0 (2021-04-20)

---

- Bumped OpenTelemetry Collector to v0.24.0 ([#251](https://github.com/open-telemetry/opentelemetry-operator/pull/251), [@jnodorp-jaconi](https://github.com/jnodorp-jaconi))
- Allow resource configuration on collector spec ([#248](https://github.com/open-telemetry/opentelemetry-operator/pull/248), [@jnodorp-jaconi](https://github.com/jnodorp-jaconi))

  0.23.0 (2021-04-04)

---

- Bumped OpenTelemetry Collector to v0.23.0

  0.22.0 (2021-03-11)

---

- Bumped OpenTelemetry Collector to v0.22.0

  0.21.0 (2021-03-09)

---

- Bumped OpenTelemetry Collector to v0.21.0
- Restart collector pod when config is updated ([#215](https://github.com/open-telemetry/opentelemetry-operator/pull/215), [@bhiravabhatla](https://github.com/bhiravabhatla))
- Add permissions for opentelemetry finalizer resource ([#212](https://github.com/open-telemetry/opentelemetry-operator/pull/212), [@rubenvp8510](https://github.com/rubenvp8510))
- fix: collector selection should not fail if there is a single sidecar ([#210](https://github.com/open-telemetry/opentelemetry-operator/pull/210), [@vbehar](https://github.com/vbehar))

  0.20.0 (2021-02-11)

---

- Bumped OpenTelemetry Collector to v0.20.0
- Add correct boundary to integer parsing ([#187](https://github.com/open-telemetry/opentelemetry-operator/pull/187), [@jpkrohling](https://github.com/jpkrohling))

  0.19.0 (2021-01-27)

---

- Bumped OpenTelemetry Collector to v0.19.0

  0.18.1 (2021-01-25)

---

- Fixed testing image from being used in non-test artifacts (fixes #170) ([#171](https://github.com/open-telemetry/opentelemetry-operator/pull/171), [@gramidt](https://github.com/gramidt))

  0.18.0 (2021-01-22)

---

- Bumped OpenTelemetry Collector to v0.18.0 ([#169](https://github.com/open-telemetry/opentelemetry-operator/pull/169), [@jpkrohling](https://github.com/jpkrohling))

  0.17.1 (2020-12-17)

---

- Set env vars correctly in workflow steps ([#152](https://github.com/open-telemetry/opentelemetry-operator/pull/152), [@jpkrohling](https://github.com/jpkrohling))
- Add permissions for leases.coordination.k8s.io ([#151](https://github.com/open-telemetry/opentelemetry-operator/pull/151), [@jpkrohling](https://github.com/jpkrohling))
- Adjust container image tags ([#148](https://github.com/open-telemetry/opentelemetry-operator/pull/148), [@jpkrohling](https://github.com/jpkrohling))

  0.17.0 (2020-12-16)

---

- Bumped OpenTelemetry Collector to v0.17.0 ([#144](https://github.com/open-telemetry/opentelemetry-operator/pull/144), [@jpkrohling](https://github.com/jpkrohling))
- Refactor how images are pushed ([#138](https://github.com/open-telemetry/opentelemetry-operator/pull/138), [@jpkrohling](https://github.com/jpkrohling))

  0.16.0 (2020-12-03)

---

- Bumped OpenTelemetry Collector to v0.16.0 ([#135](https://github.com/open-telemetry/opentelemetry-operator/pull/135), [@jpkrohling](https://github.com/jpkrohling))
- Fix image prefix for release image ([#133](https://github.com/open-telemetry/opentelemetry-operator/pull/133), [@jpkrohling](https://github.com/jpkrohling))
- Explicitly set Service Port Protocol for Jaeger Receivers ([#117](https://github.com/open-telemetry/opentelemetry-operator/pull/117), [@KingJ](https://github.com/KingJ))

_Note: The default port for the OTLP receiver has been changed from 55680 to 4317. To keep compatibility with your existing workload, the operator is now generating a service with the two port numbers by default. Both have 4317 as the target port._

## 0.15.0 (2020-11-27)

- Bumped OpenTelemetry Collector to v0.15.0 ([#131](https://github.com/open-telemetry/opentelemetry-operator/pull/131), [@jpkrohling](https://github.com/jpkrohling))

  0.14.0 (2020-11-09)

---

- Bumped OpenTelemetry Collector to v0.14.0 ([#112](https://github.com/open-telemetry/opentelemetry-operator/pull/112), [@jpkrohling](https://github.com/jpkrohling))

_Note: The `tailsampling` processor was moved to the contrib repository, requiring a manual intervention in case this processor is being used: either replace the image with the contrib one (v0.14.0, which includes this processor), or remove the processor._

## 0.13.0 (2020-10-22)

- Bumped OpenTelemetry Collector to v0.13.0 ([#101](https://github.com/open-telemetry/opentelemetry-operator/pull/101), [@dengliming](https://github.com/dengliming))
- Allow for spec.Env to be set on the OTEL Collector Spec ([#94](https://github.com/open-telemetry/opentelemetry-operator/pull/94), [@ekarlso](https://github.com/ekarlso))

_Note: The `groupbytrace` processor was moved to the contrib repository, requiring a manual intervention in case this processor is being used: either replace the image with the contrib one (v0.13.1, which includes this processor), or remove the processor._

## 0.12.0 (2020-10-12)

- Bumped OpenTelemetry Collector to v0.12.0 ([#81](https://github.com/open-telemetry/opentelemetry-operator/pull/81), [@jpkrohling](https://github.com/jpkrohling))
- Remove use of deprecated controller runtime log API ([#78](https://github.com/open-telemetry/opentelemetry-operator/pull/78), [@bvwells](https://github.com/bvwells))

  0.11.0 (2020-09-30)

---

- Initial release after the migration to `kubebuilder`
- Support for OpenTelemetry Collector v0.11.0
- Features:
  - Provisioning of an OpenTelemetry Collector based on the CR definition
  - Sidecar injected via webhook
  - Deployment modes: `daemonset`, `deployment`, `sidecar`
  - Automatic upgrade between collector versions
- CRs from the older version should still work with this operator
