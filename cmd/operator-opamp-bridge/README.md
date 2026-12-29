# OpAMP Bridge

OpAMP Bridge is an optional component of the OpenTelemetry Operator that can be
used to report and manage the state of OpenTelemetry Collectors in Kubernetes.
It implements the agent-side of the
[OpAMP protocol](https://opentelemetry.io/docs/specs/opamp/) and communicates
with an OpAMP server.

The OpAMP Bridge is able to:

- Report the status and effective configuration of OpenTelemetryCollector CRD
  instances in a Kubernetes cluster to an OpAMP server
- Receive OpenTelemetryCollector CRD configurations from an OpAMP server and
  perform necessary CRUD operations with the Kubernetes API server to modify
  OpenTelemetry Collector resources
- Emit its own telemetry to an OTLP/HTTP endpoint

Further information and design of the OpAMP Bridge can be found in
[OpAMP for OpenTelemetry Operator](https://docs.google.com/document/d/1M8VLNe_sv1MIfu5bUR5OV_vrMBnAI7IJN-7-IAr37JY/edit?usp=sharing).

Examples of OpAMP server implementations that the OpAMP Bridge can interact with
include [jaronoff97/opamp-elixir](https://github.com/jaronoff97/opamp-elixir)
and
[jaronoff97/opamp-operator-server](https://github.com/jaronoff97/opamp-operator-server).

## Installation

There are two main ways to install the OpAMP Bridge:

1. As part of the OpenTelemetry Operator: The OpAMP Bridge is included with the
   OpenTelemetry Operator installation and can be deployed by creating an
   OpAMPBridge custom resource.
2. Using the
   [OpenTelemetry Kube Stack Helm Chart](https://github.com/open-telemetry/opentelemetry-helm-charts/tree/main/charts/opentelemetry-kube-stack):
   The OpAMP Bridge is available as a component in the Helm chart, which serves
   as a quickstart that installs an OpenTelemetry Operator and a suite of
   collectors.

## Usage

### Standalone mode

> [!IMPORTANT]  
> If you want the bridge to be able to restart deployment pods, you MUST enable
> the `AcceptsRestartCommand` capability. This will require the patch deployment
> permissions on the bridge.

Standalone mode lets the bridge manage Collector configuration stored in
Kubernetes `ConfigMap` resources, without creating `OpenTelemetryCollector`
CRDs. This is useful when the Collector workload is managed outside the
operator, but the config still needs to be reported to and updated from an OpAMP
server.

Start the bridge with `mode: standalone` in its config file, or pass
`--mode=standalone`:

```yaml
endpoint: "<OPAMP_SERVER_ENDPOINT>"
mode: standalone
healthListenAddr: ":8081"
capabilities:
  AcceptsRemoteConfig: true
  ReportsEffectiveConfig: true
  ReportsRemoteConfig: true
standalone:
  agents:
    - namespace: default
      type: otel-collector
      description:
        non_identifying_attributes:
          deployment.environment: production
          service.namespace: payments
      workloadRef:
        apiVersion: apps/v1
        kind: Deployment
        name: my-collector
      config:
        collector:
          kind: configmap
          name: collector-config
          key: collector.yaml
```

In this mode, the bridge creates one OpAMP client connection for each entry
under `standalone.agents`. Each agent can set
`description.non_identifying_attributes` to report custom attributes to the
OpAMP server. Bridge-level `description.non_identifying_attributes` are used as
defaults for every standalone agent, and per-agent attributes override those
defaults. The bridge always reports `opentelemetry.io/opamp.bridge.mode` as
`operator` or `standalone`. Each key under an agent's `config` section is the
OpAMP config file name reported to the server. The value describes the local
Kubernetes resource that backs that file. Config resources are resolved in the
workload namespace. In the example above, the OpAMP server sees a config file
named `collector`, and the bridge maps it locally to
`ConfigMap/default/collector-config`, key `collector.yaml`.

After applying a config update, the bridge restarts the configured workload by
updating the workload pod template's `kubectl.kubernetes.io/restartedAt`
annotation. Supported workload refs are `apps/v1` `Deployment`, `DaemonSet`, and
`StatefulSet`.

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: collector-config
  namespace: default
data:
  collector.yaml: |
    receivers:
      otlp:
        protocols:
          grpc:
          http:
    exporters:
      otlphttp:
        endpoint: http://example-collector:4318
    service:
      pipelines:
        traces:
          receivers: [otlp]
          exporters: [otlphttp]
```

The bridge will not create or delete ConfigMaps in standalone mode. Remote
config updates are only applied to the configured local resource and key.

Standalone mode needs RBAC for ConfigMaps and configured workload types. The
repository includes a starter manifest at
[`manifests/standalone/rbac.yaml`](manifests/standalone/rbac.yaml).

### OpAMPBridge CRD

The [OpAMPBridge](../../docs/api/opampbridges.md) CRD is used to create an OpAMP
Bridge instance.

The following example creates an OpAMP Bridge that can report the health and
manage the state of OpenTelemetryCollector CRD instances, allowing for a
specific set of OpenTelemetry Collector components to be used:

```yaml
apiVersion: opentelemetry.io/v1alpha1
kind: OpAMPBridge
metadata:
  name: opamp-bridge
spec:
  endpoint: "<OPAMP_SERVER_ENDPOINT>"
  capabilities:
    AcceptsRemoteConfig: true
    ReportsEffectiveConfig: true
    ReportsHealth: true
    ReportsRemoteConfig: true
  componentsAllowed:
    receivers:
      - otlp
    processors:
      - memory_limiter
      - batch
    exporters:
      - otlphttp
```

### Message attestation

The bridge can accept only signed messages from the OpAMP server. It is off by default.
When it is on, the bridge sets the `RequiresPayloadTrustVerification` capability and
rejects every message it cannot verify. Do not enable `RequiresPayloadTrustVerification`
or `AcceptsPayloadTrustAnchorTOFU` in `capabilities`: the bridge rejects them.

With a fixed trust anchor, the CA certificates come from a Secret or a ConfigMap.
The key defaults to `ca.crt`:

```yaml
spec:
  messageAttestation:
    trustAnchor:
      secret:
        name: opamp-signing-ca
```

The bridge reads the certificates at startup. Restart the bridge after you replace them.

With Trust On First Use (TOFU), the bridge stores the trust anchor that the server
offers on the first connection and uses it from then on. The file must be on a writable
volume that keeps data across pod restarts; the webhook rejects `emptyDir`, `ephemeral`,
read-only mounts and volumes that are always read-only, such as `configMap` and `secret`.
The bridge must be able to create files in the directory of the anchor file. The default
bridge image runs as user and group 65532; set `podSecurityContext.fsGroup` so that the
volume is writable by that group:

```yaml
spec:
  podSecurityContext:
    fsGroup: 65532
  volumes:
    - name: tofu
      persistentVolumeClaim:
        claimName: opamp-bridge-tofu
  volumeMounts:
    - name: tofu
      mountPath: /var/lib/opamp-bridge
  messageAttestation:
    tofu:
      anchorFile: /var/lib/opamp-bridge/anchor.pem
```

The bridge never replaces a stored anchor. To enroll again, delete the file.
Enroll only over a connection with TLS certificate verification: otherwise anyone on
the network path can supply the anchor.

A `ReadWriteOnce` volume attaches to one node at a time. During a rolling update the
new pod can wait for the volume while the old pod holds it on another node. Keep the
bridge on one node with `nodeSelector` or `affinity`, or use a `ReadWriteMany` volume.

In standalone mode, set the same fields in the bridge config file:

```yaml
messageAttestation:
  trustAnchorFile: /etc/opamp-bridge/trust-anchor/ca.crt
  # or
  # tofu:
  #   anchorFile: /var/lib/opamp-bridge/anchor.pem
```

If the trust anchor does not match the server's signing certificates, the bridge keeps
running but logs `Payload trust verification failed; terminating connection` and
reconnects again and again.

Message attestation needs a bridge image at least as new as the operator. An older
bridge ignores `messageAttestation` without an error and accepts unsigned messages.
If you set `spec.image`, for example through a pinned image tag or digest in a Helm
chart, upgrade it together with the operator.

The bridge does not sign the messages it forwards to the collectors it manages.

### OpenTelemetryCollector CRD

The [OpenTelemetryCollector](../../docs/api/opentelemetrycollectors.md) CRD
needs to be annotated with a label to be operated by the OpAMP Bridge:

- `opentelemetry.io/opamp-reporting` for reporting only
- `opentelemetry.io/opamp-managed` for reporting and management

#### OpAMP Reporting

The `opentelemetry.io/opamp-reporting` label is used to enable reporting only:

```yaml
apiVersion: opentelemetry.io/v1beta1
kind: OpenTelemetryCollector
metadata:
  name: opamp-reporting-collector
  labels:
    opentelemetry.io/opamp-reporting: "true"
spec:
...
```

#### OpAMP Managed

The `opentelemetry.io/opamp-managed` label is used to enable reporting and
management:

```yaml
apiVersion: opentelemetry.io/v1beta1
kind: OpenTelemetryCollector
metadata:
  name: opamp-managed-collector
  labels:
    opentelemetry.io/opamp-managed: "true"
spec:
...
```

Alternatively, the name of an OpAMP Bridge can be set to be managed by a
specific OpAMP Bridge instance:

```yaml
apiVersion: opentelemetry.io/v1beta1
kind: OpenTelemetryCollector
metadata:
  name: opamp-managed-collector
  labels:
    opentelemetry.io/opamp-managed: opamp-bridge
spec:
...
```

### RBAC

For the OpAMP Bridge to be able to report and manage OpenTelemetryCollectors CRD
instances, Kubernetes role-based access control (RBAC) needs to be set up with
`ServiceAccount`, `ClusterRole` and `ClusterRoleBinding` resources.

To use an existing service account, the `OpAMPBridge.spec.serviceAccount` can be
set:

```yaml
apiVersion: opentelemetry.io/v1alpha1
kind: OpAMPBridge
metadata:
  name: opamp-bridge
spec:
  serviceAccount: opamp-bridge-sa
...
```

If omitted, the operator automatically creates a new service account for the
OpAMP Bridge. Its name will be a concatenation of the OpAMP Bridge's name and
the `-opamp-bridge` suffix. By default, this service account has no defined
policy, so a cluster role and a cluster role binding need to be created as per
below.

The cluster role provides the OpAMP Bridge with permissions to report and manage
OpenTelemetry Collector resources:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: opamp-bridge-role
rules:
  - apiGroups:
      - opentelemetry.io
    resources:
      - opentelemetrycollectors
    verbs:
      - "*"
  - apiGroups:
      - ""
    resources:
      - pods
    verbs:
      - get
      - list
```

The cluster role binding assigns the role above to the OpAMP Bridge service
account:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: opamp-bridge-rolebinding
subjects:
  - kind: ServiceAccount
    name: opamp-bridge-sa
    namespace: default
roleRef:
  kind: ClusterRole
  name: opamp-bridge-role
  apiGroup: rbac.authorization.k8s.io
```
