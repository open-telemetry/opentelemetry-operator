# Security

Security considerations for auto-instrumentation injection.

## Cross-namespace auto-instrumentation injection

When a pod annotation references an Instrumentation in a different namespace
(e.g. `instrumentation.opentelemetry.io/inject-java: "other-ns/my-inst"`), the operator fetches
the Instrumentation using its own ServiceAccount and injects the auto-instrumentation. No
authorization check is performed by default, so any workload can reference an Instrumentation from
another namespace.

The `--cross-namespace-access` operator flag and the `spec.crossNamespaceAccess` CR field control
this behavior.

### Operator flag: `--cross-namespace-access`

| Value        | Behavior                                                                                     |
| ------------ | -------------------------------------------------------------------------------------------- |
| `Open`       | No authorization check (default, preserving current behavior). CRs may override per resource.|
| `Authorized` | Always perform a SubjectAccessReview. The CR field is ignored.                               |
| `Disabled`   | Block all cross-namespace injection. The CR field is ignored.                                |

Set the flag via CLI argument, config file key (`cross-namespace-access`) or environment variable
(`CROSS_NAMESPACE_ACCESS`).

### CR field: `spec.crossNamespaceAccess`

This field only takes effect when the operator flag is `Open`.

| Value        | Behavior                                                                                   |
| ------------ | ------------------------------------------------------------------------------------------ |
| `Authorized` | The pod's ServiceAccount must have `get` on this Instrumentation in its namespace.          |
| `Open`       | No authorization check for this resource.                                                  |
| _(empty)_    | Inherits the operator flag value.                                                          |

When the flag is `Authorized` or `Disabled`, the flag value takes precedence and this field is
ignored.

### SubjectAccessReview check

When authorization is active, the operator performs a SubjectAccessReview checking that the pod's
ServiceAccount can `get` the referenced `Instrumentation` in the target namespace. If the check
fails, injection is skipped and a warning is logged — the pod is still created without
auto-instrumentation. Same-namespace injection is never checked.

The SAR uses the pod's ServiceAccount, not the user who created the Deployment, because
`AdmissionRequest.UserInfo` for pod-creating webhooks is the controller
(e.g. `system:serviceaccount:kube-system:replicaset-controller`), not the original user.

### RBAC setup

To authorize a ServiceAccount for cross-namespace auto-instrumentation, create a Role and
RoleBinding in the Instrumentation's namespace:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: otel-instrumentation-reader
  namespace: otel-system
rules:
- apiGroups: ["opentelemetry.io"]
  resources: ["instrumentations"]
  verbs: ["get"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: allow-auto-instrumentation
  namespace: otel-system
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: otel-instrumentation-reader
subjects:
- kind: ServiceAccount
  name: default
  namespace: app-namespace
```
