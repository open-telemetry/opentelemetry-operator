# Node.js auto-instrumentation

```bash
instrumentation.opentelemetry.io/inject-nodejs: "true"
```

Node.js resolves modules from the injected auto-instrumentation script path. If an instrumentation
package needs to load an application dependency from the application's `node_modules` directory, set
`NODE_PATH` with the application dependency path in the `Instrumentation` resource:

```yaml
spec:
  nodejs:
    env:
      - name: NODE_PATH
        value: /home/node/app/node_modules
```

## ES modules

By default the operator adds `--require /otel-auto-instrumentation-nodejs/autoinstrumentation.js` to `NODE_OPTIONS`.
This instruments modules loaded with `require`, but not modules loaded with `import`. That affects ES module
applications, and also CommonJS applications whose dependencies are ES modules: for example, `@nestjs/platform-express`
12 imports Express, so Express is not instrumented and server spans have no `http.route`.

Set `useImport` to load the auto-instrumentation with `--import` instead:

```yaml
spec:
  nodejs:
    useImport: true
```

The operator then adds `--import /otel-auto-instrumentation-nodejs/autoinstrumentation.mjs` to `NODE_OPTIONS`.
Node.js accepts `--import` in `NODE_OPTIONS` from `^18.18.0 || >=19.0.0`, and the SDK in the default image needs
Node.js `>=22.15.0`.

The default image's `autoinstrumentation.mjs` registers the ES module hooks and then starts the same SDK setup as
`autoinstrumentation.js`. On Node.js `^22.22.3 || ^24.11.1 || >=25.1.0` it registers them with `module.registerHooks`,
and on other versions with `module.register`. On Node.js versions without `module.register`, which exists in
`^18.19.0 || ^20.6.0 || >=22`, it logs a warning and starts without the hooks. This matters mainly for custom images
that reuse the file with an SDK for older Node.js versions.

Without `autoinstrumentation.mjs` in the image's `/autoinstrumentation` directory the application fails to start, so
`useImport: true` needs the default image 0.84.1-2 or later, or a custom image that provides the file. Node.js
loads the file as an ES module, so a custom one can use `import` and top-level `await`.
