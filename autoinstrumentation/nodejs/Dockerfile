# To build one auto-instrumentation image for Node.js, please:
# - Ensure the packages are installed in the `/autoinstrumentation` directory. This is required as when instrumenting the pod,
#   one init container will be created to copy all the content in `/autoinstrumentation` directory to your app's container. Then
#   update the `NODE_OPTIONS` environment variable accordingly. To achieve this, you can mimic the one in `autoinstrumentation/nodejs/Dockerfile`
#   by using multi-stage builds. In the first stage, install all the required packages in one custom directory.
#   Then in the second stage, copy the directory to `/autoinstrumentation`.
# - Ensure you have `@opentelemetry/api`, `@opentelemetry/auto-instrumentations-node`, and `@opentelemetry/sdk-node` or your customized
#   alternatives installed.
# - Grant the necessary access to `/autoinstrumentation` directory. `chmod -R go+r /autoinstrumentation`
# - For auto-instrumentation by container injection, the Linux command cp is
#   used and must be available in the image.
# - By default the operator loads `autoinstrumentation.js` with `--require`. With `useImport: true` in the
#   Instrumentation's nodejs section, it loads `autoinstrumentation.mjs` with `--import` instead, so an image
#   used with that option must also provide `autoinstrumentation.mjs` in `/autoinstrumentation`.
#   The one in this image also registers the ES module hooks before it starts the SDK.
FROM node:26.13.1@sha256:f8e5d4bb28fa55c74f1345166a082a10b7c68f22304350c1ce0d18358ae94996 AS build

WORKDIR /operator-build
COPY . .

RUN npm install

FROM busybox:1.38.0@sha256:a46257e06c82ad85242d0d38077d0a52d9896389ca60a1a59d3463db586e5fa4

COPY --from=build /operator-build/build/workspace /autoinstrumentation
COPY autoinstrumentation.mjs /autoinstrumentation/autoinstrumentation.mjs
RUN test "$(find /autoinstrumentation -type d -path '*/node_modules/import-in-the-middle' | wc -l)" -eq 1 || { echo "autoinstrumentation.mjs needs exactly one copy of import-in-the-middle in /autoinstrumentation" >&2; exit 1; }

RUN chmod -R go+r /autoinstrumentation

# Backward compatibility with old operator version
RUN cp -r /autoinstrumentation/node_modules/@opentelemetry/auto-instrumentations-node/dist/. /autoinstrumentation
RUN ln /autoinstrumentation/register.cjs /autoinstrumentation/autoinstrumentation.js
