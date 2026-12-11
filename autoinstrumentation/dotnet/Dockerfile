# To build one auto-instrumentation image for dotnet, please:
#  - Download your dotnet auto-instrumentation artifacts to the `/autoinstrumentation` directory. This is required as when instrumenting the pod,
#    one init container will be created to copy the files to your app's container.
#  - Grant the necessary access to the files in the `/autoinstrumentation` directory.
#  - Following environment variables are injected to the application container to enable the .NET auto-instrumentation.
#    CORECLR_ENABLE_PROFILING=1
#    CORECLR_PROFILER={918728DD-259F-4A6A-AC2B-B85E1B658318}
#    CORECLR_PROFILER_PATH=%InstallationLocation%/linux/OpenTelemetry.AutoInstrumentation.Native.so # for glibc based images
#    CORECLR_PROFILER_PATH=%InstallationLocation%/linux-musl/OpenTelemetry.AutoInstrumentation.Native.so # for musl based images
#    DOTNET_ADDITIONAL_DEPS=%InstallationLocation%/AdditionalDeps
#    DOTNET_SHARED_STORE=%InstallationLocation%/store
#    DOTNET_STARTUP_HOOKS=%InstallationLocation%/net/OpenTelemetry.AutoInstrumentation.StartupHook.dll
#    OTEL_DOTNET_AUTO_HOME=%InstallationLocation%
#  - For auto-instrumentation by container injection, the Linux command cp is
#    used and must be available in the image.
#  - This image is built for linux/amd64 and linux/arm64. The .NET Runtime Identifier (RID) specific
#    artifact for the target platform is downloaded and exposed under the architecture-agnostic
#    `linux`/`linux-musl` directories, with `linux-x64`/`linux-musl-x64` kept as symlinks for
#    backward compatibility with the CORECLR_PROFILER_PATH values used before multi-arch support
#    was added.
#  - When the operator.autoinstrumentation.injector feature gate is enabled, the operator loads
#    `/autoinstrumentation/libotelinject.so` (the opentelemetry-injector) via LD_PRELOAD instead of
#    setting the environment variables above. The injector expects separate glibc and musl
#    installations in `/autoinstrumentation/glibc` and `/autoinstrumentation/musl`.

# Pinned to the build host's native platform: this stage only downloads and unpacks
# prebuilt, TARGETARCH-selected zips via RUN, so it never needs to run as TARGETPLATFORM.
# Without this, cross-building (e.g. arm64 output on an amd64 runner) would run wget/unzip
# under QEMU emulation instead of natively.
FROM --platform=$BUILDPLATFORM busybox:1.38.0@sha256:a46257e06c82ad85242d0d38077d0a52d9896389ca60a1a59d3463db586e5fa4 AS downloader

ARG TARGETARCH
ARG version
# The opentelemetry-injector version is kept in injector-version.txt and passed in as a build-arg.
ARG injector_version

WORKDIR /autoinstrumentation

RUN case "${TARGETARCH}" in \
      amd64) echo x64 > /tmp/dotnet_arch ;; \
      arm64) echo arm64 > /tmp/dotnet_arch ;; \
      *) echo "unsupported TARGETARCH: ${TARGETARCH}" >&2; exit 1 ;; \
    esac

RUN wget -q -O glibc.zip "https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/download/v${version}/opentelemetry-dotnet-instrumentation-linux-glibc-$(cat /tmp/dotnet_arch).zip"
RUN wget -q -O musl.zip "https://github.com/open-telemetry/opentelemetry-dotnet-instrumentation/releases/download/v${version}/opentelemetry-dotnet-instrumentation-linux-musl-$(cat /tmp/dotnet_arch).zip"
RUN unzip glibc.zip
RUN unzip musl.zip "linux-musl-$(cat /tmp/dotnet_arch)/*" -d .
RUN mv "linux-$(cat /tmp/dotnet_arch)" linux
RUN mv "linux-musl-$(cat /tmp/dotnet_arch)" linux-musl
RUN ln -s linux "linux-$(cat /tmp/dotnet_arch)"
RUN ln -s linux-musl "linux-musl-$(cat /tmp/dotnet_arch)"
RUN rm glibc.zip musl.zip
# Both libc flavors share one installation, so each injector root links to its entries.
RUN mkdir .glibc .musl && \
    for f in *; do ln -s "../$f" ".glibc/$f" && ln -s "../$f" ".musl/$f"; done && \
    mv .glibc glibc && mv .musl musl
RUN wget -q -O libotelinject.so "https://github.com/open-telemetry/opentelemetry-injector/releases/download/v${injector_version}/libotelinject_${TARGETARCH}.so"
RUN chmod -R go+r .

FROM busybox:1.38.0@sha256:a46257e06c82ad85242d0d38077d0a52d9896389ca60a1a59d3463db586e5fa4


COPY --from=downloader /autoinstrumentation /autoinstrumentation
