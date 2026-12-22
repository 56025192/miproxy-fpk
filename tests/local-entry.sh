#!/bin/bash
# No host changes or elevated privileges. Exercise the entry with a stub service.
set -euo pipefail
cd "$(dirname "$0")/.."
bash -n scripts/local-entry.sh
go test ./scripts/local-prepare.go ./scripts/local-prepare_test.go
if (( EUID == 0 )); then
    echo 'SKIP user-mode wrapper test when running as root'
    exit 0
fi
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
export TRIM_APPDEST="$work/app" TRIM_UID="$EUID" TRIM_GID="$(id -g)"
mkdir -p "$TRIM_APPDEST/server"
cat > "$TRIM_APPDEST/server/manager-bin" <<'STUB'
#!/bin/bash
set -eu
[[ $EUID != 0 && $EUID == "$TRIM_UID" && $(id -g) == "$TRIM_GID" ]]
echo "$1"
STUB
chmod +x "$TRIM_APPDEST/server/manager-bin"
for action in install upgrade config refresh start stop restart status uninstall; do
    [[ $(scripts/local-entry.sh "$action") == "$action" ]]
done
if TRIM_UID=0 scripts/local-entry.sh start 2>/dev/null; then exit 1; fi
if TRIM_GID=0 scripts/local-entry.sh start 2>/dev/null; then exit 1; fi
if scripts/local-entry.sh bogus 2>/dev/null; then exit 1; fi
echo 'PASS non-root lifecycle entry, rejected invalid identities and unsupported actions'
