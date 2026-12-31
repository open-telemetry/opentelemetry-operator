# To build one auto-instrumentation image for Python, please:
# - Install packages under /autoinstrumentation for glibc and /autoinstrumentation-musl for musl.
#   Append -abi3t to each directory name for free-threaded CPython. The init container copies
#   the selected directory to a shared volume on the application's PYTHONPATH.
# - Ensure you have `opentelemetry-distro` and `opentelemetry-instrumentation` or your customized alternatives installed.
#   Those two packages are essential to Python auto-instrumentation.
# - Grant read access to all package directories.
# - For auto-instrumentation by container injection, the Linux command cp is
#   used and must be available in the image.
FROM quay.io/pypa/manylinux_2_28:2026.12.24-1@sha256:71af962dc69d852113584f767fda88ab9d41f17227de903ae611736df3cbdcff AS build

WORKDIR /operator-build
COPY requirements.txt build-abi3t.sh ./
RUN /opt/python/cp315-cp315/bin/python -m pip install --target /abi3 -r requirements.txt
RUN sh build-abi3t.sh cp314-cp314t cp315-cp315t

FROM quay.io/pypa/musllinux_1_2:2026.12.24-1@sha256:0dd4867be144385f5e7634816d815402c7e31b9268134604beed0dfb66b99f4d AS build-musl

WORKDIR /operator-build
COPY requirements.txt build-abi3t.sh ./
RUN /opt/python/cp315-cp315/bin/python -m pip install --target /abi3 -r requirements.txt
RUN sh build-abi3t.sh cp314-cp314t cp315-cp315t

# PyPA stopped shipping 3.13t when it added 3.15t. See pypa/manylinux@638a318520.
FROM quay.io/pypa/manylinux_2_28:2026.05.02-2@sha256:d9c1da0b79cb228b40926032a7af31eaa150b528fc26436f7f4071273366930b AS build-abi3t-313

WORKDIR /operator-build
COPY --from=build /operator-build .
RUN sh build-abi3t.sh cp313-cp313t

FROM quay.io/pypa/musllinux_1_2:2026.05.02-2@sha256:05bb34428a7586fc06c6d1dc8bdbf5ffb7d3bf118f209bcb33df3136122389cc AS build-musl-abi3t-313

WORKDIR /operator-build
COPY --from=build-musl /operator-build .
RUN sh build-abi3t.sh cp313-cp313t

FROM busybox:1.38.0@sha256:a46257e06c82ad85242d0d38077d0a52d9896389ca60a1a59d3463db586e5fa4

COPY --from=build /abi3 /autoinstrumentation
COPY --from=build-musl /abi3 /autoinstrumentation-musl
COPY --from=build-abi3t-313 /operator-build/workspace /autoinstrumentation-abi3t
COPY --from=build-musl-abi3t-313 /operator-build/workspace /autoinstrumentation-musl-abi3t

RUN chmod -R go+r /autoinstrumentation*
