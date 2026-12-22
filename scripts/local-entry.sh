#!/bin/bash -p
# Local FPK only. fnOS keeps cmd/ outside the package-writable target/.
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
unset LD_PRELOAD LD_LIBRARY_PATH BASH_ENV ENV
umask 077
fail() {
    printf 'MiProxy: %s\n' "$*" >&2
    if [[ -n ${TRIM_TEMP_LOGFILE:-} ]]; then printf '%s\n' "$*" > "$TRIM_TEMP_LOGFILE"; fi
    exit 1
}
case "${1:-}" in
    install|upgrade|config|refresh|start|stop|restart|status|uninstall) ;;
    *) fail '未知操作' ;;
esac
manager="${TRIM_APPDEST:?}/server/manager-bin"
if (( EUID != 0 )); then
    [[ ${TRIM_UID:-$EUID} == "$EUID" && ${TRIM_GID:-$(id -g)} == "$(id -g)" ]] || fail '当前身份与应用用户不符'
    exec "$manager" "$@"
fi

# Never take a target identity from a wizard or a writable settings file.
# Some lifecycle hooks omit TRIM_UID/GID. Use only the declared account.
export TRIM_UID="${TRIM_UID:-$(id -u miproxy)}" TRIM_GID="${TRIM_GID:-$(id -g miproxy)}"
[[ ${TRIM_UID:-} =~ ^[1-9][0-9]*$ && ${TRIM_GID:-} =~ ^[1-9][0-9]*$ ]] || fail '飞牛未分配独立的应用用户'
[[ $(id -u miproxy) == "$TRIM_UID" && $(id -g miproxy) == "$TRIM_GID" ]] || fail '飞牛应用账号与 miproxy 不符'
[[ -x /usr/bin/setpriv ]] || fail '系统缺少 setpriv，已拒绝以 root 运行管理服务'
# This helper is shipped next to this script and is never read from the app data.
"$(dirname -- "$0")/local-prepare" "$1"
export HOME="${TRIM_PKGVAR:?}" USER=miproxy LOGNAME=miproxy
# File capabilities require CAP_NET_ADMIN in the bounding set. It is not
# effective, permitted, inheritable or ambient on the management process.
exec /usr/bin/setpriv --reuid="$TRIM_UID" --regid="$TRIM_GID" --clear-groups \
    --inh-caps=-all --ambient-caps=-all --bounding-set=-all,+net_admin \
    "$manager" "$@"
