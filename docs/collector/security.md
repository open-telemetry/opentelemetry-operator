# Security and RBAC

Security considerations when running collectors under the operator, and the admission and RBAC
controls available to constrain what a collector can do.

## Privileged pod settings in the collector spec

> [!WARNING]
> The `OpenTelemetryCollector` spec exposes host-level pod settings — `hostPath` volumes,
> `hostNetwork`, `hostPID`, privileged security contexts — and the operator passes them to the
> generated workload as written. Anyone who can create an `OpenTelemetryCollector` gets everything
> those settings allow, which in `mode: daemonset` means root on every node. Treat `create` on
> `opentelemetrycollectors.opentelemetry.io` as equivalent to `create` on `daemonsets.apps`.

### What the spec exposes

These fields are copied into the generated PodSpec verbatim. The operator applies no security
filtering to them, and the validating webhook does not inspect them.


| Field                                                    | What it grants                                                                                    |
| -------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| `spec.volumes` with `hostPath`                           | Read/write access to any path on the node's filesystem                                            |
| `spec.hostNetwork`                                       | The node's network namespace, including loopback-only node services                               |
| `spec.hostPID`                                           | The node's PID namespace, and visibility into every process on it                                 |
| `spec.securityContext`                                   | `privileged`, added capabilities, `runAsUser: 0`                                                  |
| `spec.podSecurityContext`                                | Pod-level UID/GID, sysctls, `fsGroup`                                                             |
| `spec.initContainers`, `spec.additionalContainers`       | Arbitrary images and commands in the collector's pod, with their own security contexts and mounts |
| `spec.serviceAccount`                                    | The pod runs with an existing ServiceAccount's token, and so with its permissions                 |
| `spec.tolerations`, `spec.nodeSelector`, `spec.affinity` | Placement on control-plane or otherwise restricted nodes                                          |


Both served API versions, `v1alpha1` and `v1beta1`, expose them.

### Why they exist

Node-level telemetry requires node-level access:

- `filelog` reads container logs from `/var/log/pods`, which requires a `hostPath` volume.
- `hostmetrics` reads the host's `/proc` and `/sys`, and needs `hostPID` to attribute metrics to
processes outside its own namespace.
- eBPF components such as the [OBI eBPF receiver](../use-cases/obi-ebpf-receiver.md) need
`/sys/fs/cgroup` from the host plus capabilities like `BPF`, `PERFMON` and `SYS_PTRACE`.
- Receivers that bind node ports, such as statsd, need `hostNetwork`.

Rejecting these by default would break the operator's primary use case. Running a collector with them
set is normal.

### Running with a restricted security context

Collectors that do not need host access can run with a restricted security context. Add these fields to
the OpenTelemetryCollector `spec`; the collector `config` does not need to change.

For a collector running as a Deployment:

```yaml
mode: deployment
podSecurityContext:
  runAsNonRoot: true
  seccompProfile:
    type: RuntimeDefault
securityContext:
  runAsNonRoot: true
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities:
    drop:
      - ALL
  seccompProfile:
    type: RuntimeDefault
```

For sidecar mode, apply the same container security context to the injected collector:

```yaml
mode: sidecar
securityContext:
  runAsNonRoot: true
  allowPrivilegeEscalation: false
  readOnlyRootFilesystem: true
  capabilities:
    drop:
      - ALL
  seccompProfile:
    type: RuntimeDefault
```

Pod-level settings belong to the application workload in sidecar mode. Set them in the application
pod's `spec.securityContext` (`spec.template.spec.securityContext` for a Deployment) when required.

Omit `runAsUser` and `runAsGroup` on OpenShift so that its SecurityContextConstraints can assign an
appropriate UID. On other platforms, set a non-zero `runAsUser` if the collector image does not already
use a non-root numeric user. Components that write to the filesystem need a writable volume when
`readOnlyRootFilesystem` is enabled.

### Restricting the fields

If unprivileged users need to create `OpenTelemetryCollector` resources, block the fields at admission.

#### Pod Security Admission

Labelling the namespace `baseline` or `restricted` blocks `hostPath`, `hostNetwork`, `hostPID` and
privileged containers on the resulting pods:

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: tenant-a
  labels:
    pod-security.kubernetes.io/enforce: baseline
    pod-security.kubernetes.io/enforce-version: latest
```

The CR is still admitted and only the pods are rejected, so the user sees a healthy-looking resource
whose DaemonSet produces no pods, with the reason in the DaemonSet's events. PSA also does not
constrain `spec.serviceAccount`, `spec.tolerations` or `spec.nodeSelector`.

#### ValidatingAdmissionPolicy

Rejecting the CR gives a clear error at apply time. Built into Kubernetes, GA since 1.30:

```yaml
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicy
metadata:
  name: otel-collector-restrict-privileged
spec:
  failurePolicy: Fail
  matchConstraints:
    resourceRules:
      - apiGroups: ["opentelemetry.io"]
        apiVersions: ["v1alpha1", "v1beta1"]
        operations: ["CREATE", "UPDATE"]
        resources: ["opentelemetrycollectors"]
  validations:
    - expression: "!has(object.spec.hostNetwork) || !object.spec.hostNetwork"
      message: "spec.hostNetwork is not allowed"
    - expression: "!has(object.spec.hostPID) || !object.spec.hostPID"
      message: "spec.hostPID is not allowed"
    - expression: "!has(object.spec.volumes) || object.spec.volumes.all(v, !has(v.hostPath))"
      message: "hostPath volumes are not allowed"
    - expression: >-
        !has(object.spec.securityContext) ||
        !has(object.spec.securityContext.privileged) ||
        !object.spec.securityContext.privileged
      message: "privileged security contexts are not allowed"
    - expression: >-
        !has(object.spec.additionalContainers) ||
        object.spec.additionalContainers.all(c,
          !has(c.securityContext) ||
          !has(c.securityContext.privileged) ||
          !c.securityContext.privileged)
      message: "privileged additionalContainers are not allowed"
    - expression: >-
        !has(object.spec.initContainers) ||
        object.spec.initContainers.all(c,
          !has(c.securityContext) ||
          !has(c.securityContext.privileged) ||
          !c.securityContext.privileged)
      message: "privileged initContainers are not allowed"
    - expression: >-
        !has(object.spec.targetAllocator) ||
        !has(object.spec.targetAllocator.securityContext) ||
        !has(object.spec.targetAllocator.securityContext.privileged) ||
        !object.spec.targetAllocator.securityContext.privileged
      message: "privileged security contexts are not allowed on the embedded target allocator"
```

Bind it to the namespaces holding untrusted collectors, leaving platform namespaces free to run
privileged node collectors:

```yaml
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicyBinding
metadata:
  name: otel-collector-restrict-privileged
spec:
  policyName: otel-collector-restrict-privileged
  validationActions: ["Deny"]
  matchResources:
    namespaceSelector:
      matchLabels:
        otel-collector-privileged: "false"
```

#### Kyverno

The same expressions work in a `ClusterPolicy`, which adds an `Audit` mode for finding out what a
policy would break before enforcing it:

```yaml
apiVersion: kyverno.io/v1
kind: ClusterPolicy
metadata:
  name: otel-collector-restrict-privileged
spec:
  validationFailureAction: Enforce
  background: false
  rules:
    - name: block-privileged-pod-fields
      match:
        any:
          - resources:
              kinds:
                - opentelemetry.io/v1alpha1/OpenTelemetryCollector
                - opentelemetry.io/v1beta1/OpenTelemetryCollector
              namespaces: ["tenant-*"]
      validate:
        cel:
          expressions:
            - expression: "!has(object.spec.hostNetwork) || !object.spec.hostNetwork"
              message: "spec.hostNetwork is not allowed"
            - expression: "!has(object.spec.hostPID) || !object.spec.hostPID"
              message: "spec.hostPID is not allowed"
            - expression: "!has(object.spec.volumes) || object.spec.volumes.all(v, !has(v.hostPath))"
              message: "hostPath volumes are not allowed"
```

## Automatic RBAC for collector ServiceAccounts

Some collector components need Kubernetes RBAC, for example the `k8sattributes` processor reads
pods and namespaces. When the operator's ServiceAccount can create `ClusterRole`s and
`ClusterRoleBinding`s (or `Role`s and `RoleBinding`s), the operator grants the collector's
ServiceAccount the permissions its configuration requires.

The collector webhook rejects a collector whose configuration requires permissions that neither
the collector's ServiceAccount nor the requesting user holds. When a user who holds all the
required permissions creates the collector, or changes its ServiceAccount or the permissions its
configuration requires, the webhook records this on the collector in the
`opentelemetry.io/rbac-authorized` annotation. The operator then grants the required permissions,
and recreates them when they are deleted. Without a valid annotation, the operator adds no
permissions: it keeps only those it granted the collector's ServiceAccount before, through the role
and binding it created for the collector, and reports the others in a `RBACPermissionsWithheld`
Warning event on the collector.

The annotation value is keyed by a random key that the operator stores in the
`opentelemetry-operator-rbac-authz` Secret in its namespace, so it cannot be set by hand. The
operator needs permission to get and create Secrets in its namespace; without it, the operator
adds no permissions. Anyone who can read Secrets in the operator namespace can create a valid
annotation, so restrict that access to cluster administrators.

A collector created before the operator could create RBAC, or before the operator version that
added the annotation, has no valid annotation. The same applies when a new operator version
requires more permissions for a component. In these cases the operator keeps the permissions it
granted before and reports the missing ones in the event. To grant them, a user who holds all the
required permissions sets the annotation:

```shell
kubectl annotate opentelemetrycollector <name> -n <namespace> opentelemetry.io/rbac-authorized=update --overwrite
```

The webhook replaces the value with a valid one, or removes the annotation when the user does not
hold all the required permissions. Other updates, such as label changes or the operator's own
updates, keep a valid annotation but never add one.

Because permissions granted before are kept, a permission that was granted before the annotation
existed stays granted. To remove it, delete the `ClusterRole` or `Role` the operator created for the
collector, or its binding. Without a valid annotation, the operator does not recreate them. A
change of the collector's ServiceAccount without a valid annotation also removes the permissions,
because they were granted to the previous ServiceAccount.

Permissions that the collector's ServiceAccount holds through other bindings, for example ones an
administrator created, are not added to the operator's role. The collector keeps them through those
bindings, and the event still lists them.
