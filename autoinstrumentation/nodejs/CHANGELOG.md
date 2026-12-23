# Changelog — Node.js auto-instrumentation image

All notable changes to the OpenTelemetry Node.js auto-instrumentation image
(`ghcr.io/open-telemetry/opentelemetry-operator/autoinstrumentation-nodejs`) are
recorded here, one entry per published `<sdk-version>-<revision>` image tag. See
[../README.md](../README.md) for the tagging scheme.

Entries are added automatically by the autoinstrumentation-revision tooling when
the image's SDK version or contents change; see [../README.md](../README.md).

## 0.84.1-2

- Add `autoinstrumentation.mjs`, which the operator loads with `--import` when `useImport` is set. It registers the ES module hooks before it starts the SDK.

## 0.84.1-1

- Update Node.js auto-instrumentation from 0.83.1 to 0.84.1. (#6026)

## 0.83.1-2

- Rebuild Node.js auto-instrumentation image (base image or dependency update). (#6000)

## 0.83.1-1

- Update Node.js auto-instrumentation from 0.83.0 to 0.83.1. (#5943)

## 0.83.0-3

- Rebuild Node.js auto-instrumentation image (base image or dependency update). (#5945)

## 0.83.0-2

- Rebuild Node.js auto-instrumentation image (base image or dependency update). (#5914)

## 0.83.0-1

- Update Node.js auto-instrumentation from 0.82.0 to 0.83.0. (#5905)

## 0.82.0-5

- Rebuild Node.js auto-instrumentation image (base image or dependency update). (#5899)

## 0.82.0-4

- Rebuild Node.js auto-instrumentation image (base image or dependency update).

## 0.82.0-3

- Rebuild Node.js auto-instrumentation image (base image or dependency update). (#5879)

## 0.82.0-2

- Rebuild Node.js auto-instrumentation image (base image or dependency update). (#5770)

## 0.82.0-1

- Update Node.js auto-instrumentation from 0.81.2 to 0.82.0. (#5798)

## 0.81.2-1

- Update Node.js auto-instrumentation from 0.78.0 to 0.81.2. (#5359)

## 0.78.0-6

- Rebuild Node.js auto-instrumentation image (base image or dependency update). (#5759)

## 0.78.0-5

- Rebuild Node.js auto-instrumentation image (base image or dependency update). (#5671)

## 0.78.0-4

- Rebuild Node.js auto-instrumentation image (base image or dependency update). (#5633)

## 0.78.0-3

- Initial changelog entry for the OpenTelemetry Node.js auto-instrumentation image.
