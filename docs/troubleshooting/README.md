# Troubleshooting

This page collects debug tips for identifying common issues and improving the operator's reliability.

## Customizing Logs Output
By the default the Operator's log format is console like you can see below:
```bash
2024-05-06T11:55:11+02:00	INFO	setup	Prometheus CRDs are installed, adding to scheme.
2024-05-06T11:55:11+02:00	INFO	setup	Openshift CRDs are not installed, skipping adding to scheme.
2024-05-06T11:55:11+02:00	INFO	setup	the env var WATCH_NAMESPACE isn't set, watching all namespaces
2024-05-06T11:55:11+02:00	INFO	Webhooks are disabled, operator is running an unsupported mode	{"ENABLE_WEBHOOKS": "false"}
2024-05-06T11:55:11+02:00	INFO	setup	starting manager
```

If it is necessary to customize the log format, so you can use one of the following parameters:
- `--zap-devel`:                                        Development Mode defaults(encoder=consoleEncoder,logLevel=Debug,stackTraceLevel=Warn). Production Mode defaults(encoder=jsonEncoder,logLevel=Info,stackTraceLevel=Error) (default false)
- `--zap-encoder`:                               Zap log encoding (one of 'json' or 'console')
- `--zap-log-level`                              Zap Level to configure the verbosity of logging. Can be one of 'debug', 'info', 'error', or any integer value > 0 which corresponds to custom debug levels of increasing verbosity
- `--zap-stacktrace-level`                        Zap Level at and above which stacktraces are captured (one of 'info', 'error', 'panic').
- `--zap-time-encoding`                   Zap time encoding (one of 'epoch', 'millis', 'nano', 'iso8601', 'rfc3339' or 'rfc3339nano'). Defaults to 'epoch'.
- The following parameters are effective only if the `--zap-encoder=json`:
  - `zap-message-key`: The message key to be used in the customized Log Encoder
  - `zap-level-key`: The level key to be used in the customized Log Encoder
  - `zap-time-key`: The time key to be used in the customized Log Encoder
  - `zap-level-format`: The level format to be used in the customized Log Encoder

Running the Operator with the parameters `--zap-encoder=json`, `--zap-message-key="msg"`, `zap-level-key="severity"`,`zap-time-key="timestamp"`,`zap-level-format="uppercase"` you should see the following output:
```bash
{"severity":"INFO","timestamp":"2024-05-07T16:23:35+02:00","logger":"setup","msg":"Prometheus CRDs are installed, adding to scheme."}
{"severity":"INFO","timestamp":"2024-05-07T16:23:35+02:00","logger":"setup","msg":"Openshift CRDs are not installed, skipping adding to scheme."}
{"severity":"INFO","timestamp":"2024-05-07T16:23:35+02:00","logger":"setup","msg":"the env var WATCH_NAMESPACE isn't set, watching all namespaces"}
{"severity":"INFO","timestamp":"2024-05-07T16:23:35+02:00","msg":"Webhooks are disabled, operator is running an unsupported mode","ENABLE_WEBHOOKS":"false"}
{"severity":"INFO","timestamp":"2024-05-07T16:23:35+02:00","logger":"setup","msg":"starting manager"}
```

## Pod Mutation Metrics

The pod mutation webhook, which handles sidecar injection and auto-instrumentation, never blocks pod creation. When it fails to handle a request, the pod is created without the change and the failure is only visible in the Operator logs and events. The Operator metrics endpoint exposes a counter that can be used to alert on these failures:

- `opentelemetry_operator_pod_mutation_errors_total`: requests the webhook failed to handle, or that a mutator skipped because of a misconfiguration. The `stage` label is one of `decode`, `namespace_lookup`, `mutate`, `marshal` or `skipped`. For the `mutate` and `skipped` stages, the `mutator` label is `sidecar` or `instrumentation`.

For example, `sum(rate(opentelemetry_operator_pod_mutation_errors_total{mutator="instrumentation"}[5m]))` shows how often auto-instrumentation failed. To get an error ratio, divide by the request count that controller-runtime already exposes, `controller_runtime_webhook_requests_total{webhook="/mutate-v1-pod"}`. Its `code` label is the HTTP status of the response, which stays 200 when the webhook reports an error to the API server, so it cannot be used to count failures.

The `mutate` stage counts errors that a mutator returns. Some common misconfigurations are only logged: the mutator skips the injection, returns no error and the pod is created unchanged. These are counted in the `skipped` stage, with a `reason` label:

- `no_collector`: `sidecar.opentelemetry.io/inject` is `"true"` and the namespace has no `OpenTelemetryCollector` in `sidecar` mode.
- `multiple_collectors`: the same, but the namespace has more than one.
- `collector_not_sidecar`: the annotation names a collector that is not in `sidecar` mode.
- `language_not_enabled`: an auto-instrumentation annotation asks for a language that is not enabled in the Operator.
- `invalid_containers`: multi-instrumentation is enabled and the container names set for the instrumentations are not valid, for example a container listed twice for one language.

Cases where nothing is logged as a problem, such as a pod that was expected to be instrumented but has no annotation, are not counted.

If a pod was not injected or instrumented and the error counter did not move for any stage, check the Operator logs.
