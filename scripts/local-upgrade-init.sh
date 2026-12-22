#!/bin/bash -p
set -eu
# A local edition can use the already protected, non-root supervisor.
# Do not execute an older package's writable binaries as root.
if [[ -x "${TRIM_APPDEST:?}/server/manager-bin" ]]; then
    exec "$(dirname -- "$0")/local-entry.sh" stop
fi
for pidfile in "${TRIM_PKGVAR:?}/run/manager.pid" "$TRIM_PKGVAR/app.pid"; do
    if [[ -f "$pidfile" && ! -L "$pidfile" ]]; then
        pid=
        read -r -n 40 pid _ < "$pidfile" || true
        if [[ $pid =~ ^[1-9][0-9]*$ && -e /proc/$pid/stat ]]; then
            echo '请先在应用中心停止旧版 MiProxy，再执行更新。' >&2
            exit 1
        fi
    fi
done
