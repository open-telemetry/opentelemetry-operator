import * as module from "node:module";
import { supportsSyncHooks } from "import-in-the-middle/supports-sync-hooks.mjs";

if (supportsSyncHooks()) {
  const { register } = await import("import-in-the-middle/register-hooks.mjs");
  register();
} else if (typeof module.register === "function") {
  module.register("@opentelemetry/instrumentation/hook.mjs", import.meta.url);
} else {
  console.warn(
    `OpenTelemetry: module.register is not available in Node.js ${process.version}, so modules loaded with import are not instrumented. It needs Node.js ^18.19.0 || ^20.6.0 || >=22.`,
  );
}

await import("@opentelemetry/auto-instrumentations-node/register");
