# CRD Changelog

This document explains major changes made in new CRD versions. It is intended to help users migrate and take
advantage of the new features.

## TargetAllocator.opentelemetry.io/v1alpha1

The target allocator is an application that can allocate Prometheus scrape targets to OpenTelemetry Collectors using the prometheus receiver,
allowing transparent horizontal scaling for Prometheus metrics collection. You can learn more in the target allocator's [README](../target-allocator/README.md).

Until now, it could be enabled via the `targetAllocator` sub-resource in the OpenTelemetryCollector CR. This was, and continues to be fine for
simpler use cases. Some users needed to customize the target allocator further, and embedding all the required attributes in the
OpenTelemetryCollector CR would've made it unnecessarily large. Instead, we introduced a separate CRD for the target allocator.

The following OpenTelemetryCollector CR:

```yaml
apiVersion: opentelemetry.io/v1beta1
kind: OpenTelemetryCollector
metadata:
  name: simplest
spec:
  targetAllocator:
     enabled: true
     prometheusCR:
        enabled: true
  config:
    receivers:
      prometheus:
         config:
            scrape_configs: []
    processors:
    exporters:
      debug: {}
    service:
      pipelines:
        traces:
          receivers: [prometheus]
          processors: []
          exporters: [debug]
```

is now equivalent to the pair:

```yaml
apiVersion: opentelemetry.io/v1beta1
kind: OpenTelemetryCollector
metadata:
  name: simplest
  labels:
     opentelemetry.io/target-allocator: simplest-ta
spec:
  config:
    receivers:
      prometheus:
         config:
            scrape_configs: []
    processors:
    exporters:
      debug: {}
    service:
      pipelines:
        traces:
          receivers: [prometheus]
          processors: []
          exporters: [debug]
---
apiVersion: opentelemetry.io/v1alpha1
kind: TargetAllocator
metadata:
   name: simplest-ta
spec:
   prometheusCR:
      enabled: true
```

> [!NOTE]  
> The OpenTelemetryCollector is connected to the TargetAllocator by setting the `opentelemetry.io/target-allocator` label on the former.

## OpenTelemetryCollector.opentelemetry.io/v1beta1 

### Migration

Starting with v0.164.0, the Operator's CRD stops serving the `v1alpha1` API for
`OpenTelemetryCollector`. Before upgrading, update manifests and API clients
to use `opentelemetry.io/v1beta1`. See [Structured Configuration](#structured-configuration)
for how to convert `spec.config` from a string to an object.

Migrate stored objects while the installed Operator still supports conversion
from `v1alpha1`. Reading an object through the `v1beta1` API leaves its stored
representation unchanged.

1. Confirm that `v1beta1` is marked as the storage version in the
   `opentelemetrycollectors.opentelemetry.io` CRD.
2. Rewrite the stored objects across all namespaces.
   - If the [Kubernetes storage version migration API][storage_version_migration]
     is enabled, create a `StorageVersionMigration` for the
     `opentelemetrycollectors` resource in the `opentelemetry.io` group.
     Wait until its `Succeeded` condition is `True` before continuing.
   - To migrate manually, list the collectors first. If the list contains
     objects, write them back unchanged through the `v1beta1` API.

     ```bash
     kubectl get opentelemetrycollectors.v1beta1.opentelemetry.io --all-namespaces -o json |
       kubectl replace -f -
     ```

3. Confirm that every object was rewritten. If you migrated manually and
   `status.storedVersions` still lists `v1alpha1`, remove it once all
   replacements have succeeded.

   ```bash
   kubectl patch customresourcedefinitions opentelemetrycollectors.opentelemetry.io \
     --subresource='status' \
     --type='merge' \
     -p '{"status":{"storedVersions":["v1beta1"]}}'
   ```

Check that `status.storedVersions` contains only `v1beta1` before installing a CRD
that drops `v1alpha1` entirely. For more details, see the
[Kubernetes CRD migration guide][crd_migration_guide].

#### Operator Lifecycle Manager

If you're installing the opentelemetry-operator in OpenShift using OLM, be advised that
**only `AllNamespaces` install mode is now supported**, due to the conversion webhook from `v1beta1` to `v1alpha1`.
See [OLM docs](https://olm.operatorframework.io/docs/tasks/install-operator-with-olm/) and
[OLM operator groups docs](https://olm.operatorframework.io/docs/advanced-tasks/operator-scoping-with-operatorgroups/).

### Structured Configuration

The `Config` field containing the Collector configuration is a string in `v1alpha1`. This has some downsides:

- It's easy to make YAML formatting errors in the content.
- The field can have a lot of content, and may not show useful diffs for changes.
- It's more difficult for the operator to reject invalid configurations at admission.

To solve these issues, we've changed the type of this field to a structure aligned with OpenTelemetry Collector configuration
format. For example:

```yaml
apiVersion: opentelemetry.io/v1alpha1
kind: OpenTelemetryCollector
metadata:
  name: simplest
spec:
  config: |
    receivers:
      otlp:
        protocols:
          grpc:
          http:
    processors:
      memory_limiter:
        check_interval: 1s
        limit_percentage: 75
        spike_limit_percentage: 15

    exporters:
      debug:

    service:
      pipelines:
        traces:
          receivers: [otlp]
          processors: [memory_limiter]
          exporters: [debug]
```

becomes:

```yaml
apiVersion: opentelemetry.io/v1beta1
kind: OpenTelemetryCollector
metadata:
  name: simplest
spec:
  config:
    receivers:
      otlp:
        protocols:
          grpc: {}
          http: {}
    processors:
      memory_limiter:
        check_interval: 1s
        limit_percentage: 75
        spike_limit_percentage: 15
    exporters:
      debug: {}
    service:
      pipelines:
        traces:
          receivers: [otlp]
          processors: [memory_limiter]
          exporters: [debug]
```

> [!NOTE]  
> Empty maps, like `debug:` in the above configuration, should have an explicit value of `{}`.

### Standard label selectors for Target Allocator

Configuring the target allocator to use Prometheus CRDs can involve setting label selectors for said CRDs. In the
`v1alpha1` Collector, these were simply maps representing the required labels. In order to allow more complex label
selection rules and align with Kubernetes' recommended way of solving this kind of problem, we've switched to
[standard selectors](https://kubernetes.io/docs/concepts/overview/working-with-objects/labels/).

For example, in `v1alpha1` we'd have:

```yaml
apiVersion: opentelemetry.io/v1alpha1
kind: OpenTelemetryCollector
metadata:
  name: simplest
spec:
  targetAllocator:
    prometheusCR:
      serviceMonitorSelector:
        key: value
```

And in `v1beta1`:

```yaml
apiVersion: opentelemetry.io/v1beta1
kind: OpenTelemetryCollector
metadata:
  name: simplest
spec:
  targetAllocator:
    prometheusCR:
      serviceMonitorSelector:
        matchLabels:   
          key: value
```

> [!NOTE]  
> A `nil` selector now selects no resources, while an empty selector selects all of them. To get the old default behaviour, it's necessary to set `serviceMonitorSelector: {}`.

### Default Collector image

The OpenTelemetry Collector maintainers recently introduced a [Collector distribution][k8s_distro] specifically aimed at 
Kubernetes workloads.

Our intent is to eventually use this distribution as our default collector image, as opposed to the 
[core distribution][core_distro] we're currently using. After some debate, we've decided NOT to make this change in
`v1beta1`, but rather roll it out more gradually, and with more warning to users. See [this issue][k8s_issue] for more information.


[core_distro]: https://github.com/open-telemetry/opentelemetry-collector-releases/tree/main/distributions/otelcol
[k8s_distro]: https://github.com/open-telemetry/opentelemetry-collector-releases/tree/main/distributions/otelcol-k8s
[k8s_issue]: https://github.com/open-telemetry/opentelemetry-operator/issues/2835
[crd_migration_guide]: https://kubernetes.io/docs/tasks/extend-kubernetes/custom-resources/custom-resource-definition-versioning/#upgrade-existing-objects-to-a-new-stored-version
[storage_version_migration]: https://kubernetes.io/docs/tasks/manage-kubernetes-objects/storage-version-migration/
