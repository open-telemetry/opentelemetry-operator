#!/bin/sh
# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

set -eu

# Each free-threaded CPython minor version needs its own psutil extension.
# See open-telemetry/opentelemetry-operator#6085.
for tag in "$@"; do
    python="/opt/python/$tag/bin/python"
    if [ -d workspace/psutil ]; then
        version=$(PYTHONPATH=workspace "$python" -S -c 'from importlib.metadata import version; print(version("psutil"))')
        "$python" -m pip install --no-compile --no-deps --target "/tmp/$tag" "psutil==$version"
        cp "/tmp/$tag"/psutil/*.so workspace/psutil/
    else
        "$python" -m pip install --no-compile --target workspace -r requirements.txt
    fi

    PYTHONPATH=workspace "$python" -BS - <<'PY'
import sys
import sysconfig
from psutil import Process, _psutil_linux

assert not sys._is_gil_enabled()
assert _psutil_linux.__file__.endswith(sysconfig.get_config_var("EXT_SUFFIX"))
Process().memory_info()
PY
done
