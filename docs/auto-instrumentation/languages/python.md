# Python auto-instrumentation

Set the Python annotations on a Pod or Namespace. A Pod setting takes precedence over the Namespace setting.
All Python containers selected for injection in a Pod share the same packages.

| Annotation                                              | Values           | Default |
|---------------------------------------------------------|------------------|---------|
| `instrumentation.opentelemetry.io/otel-python-platform` | `glibc`, `musl`  | `glibc` |
| `instrumentation.opentelemetry.io/otel-python-abi`      | `abi3`, `abi3t`  | `abi3`  |

Use `abi3` for standard CPython. For free-threaded CPython 3.13t, 3.14t, or 3.15t, use `abi3t`.
The `abi3t` packages include a separate `psutil` extension for each supported Python minor version.
CPython loads the matching extension at startup. An unsupported annotation value skips Python injection.

For example, a Deployment running free-threaded CPython on Alpine uses these Pod template annotations.

```yaml
spec:
  template:
    metadata:
      annotations:
        instrumentation.opentelemetry.io/inject-python: "true"
        instrumentation.opentelemetry.io/otel-python-platform: "musl"
        instrumentation.opentelemetry.io/otel-python-abi: "abi3t"
```

For `abi3t`, use a Python auto-instrumentation image that includes the free-threaded packages
(starting with `0.67b1-2`). If you pin the image, set `spec.python.image` in the `Instrumentation` resource.
