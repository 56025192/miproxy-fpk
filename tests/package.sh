#!/usr/bin/env bash
# Validate both FPK layouts. Exercise the native one in a disposable installation.
set -euo pipefail
for package in "$@"; do
  (
    work=$(mktemp -d)
    export TRIM_APPDEST="$work/target" TRIM_PKGETC="$work/etc" TRIM_PKGVAR="$work/var"
    cleanup() {
      if [[ -f "$work/var/run/manager.pid" ]]; then "$work/cmd/main" stop; fi
      rm -rf -- "$work"
    }
    trap cleanup EXIT
    mkdir -p "$TRIM_APPDEST" "$TRIM_PKGETC" "$TRIM_PKGVAR"
    tar -xzf "$package" -C "$work"
    cd "$work"
    tar -xzf app.tgz -C target
    manager=target/server/manager
    [[ "$package" == *-standard-* ]]
    grep -q '"run-as": "package"' config/privilege
    test ! -e cmd/local-prepare && test ! -e cmd/local-entry.sh
    if grep -Eiq 'tun|CAP_NET_ADMIN' wizard/* target/ui/{index.html,console.js,console.css} manifest; then
      echo "Unexpected privileged network controls" >&2
      exit 1
    fi
    for script in cmd/* "$manager" target/server/mihomo; do test -x "$script"; done
    case "$package" in
      *x86_64.fpk) arch=x86_64; machine=x86-64; platform=x86 ;;
      *arm64.fpk) arch=aarch64; machine=aarch64; platform=arm ;;
      *) exit 1 ;;
    esac
    for page in index.html console.js console.css zashboard/index.html metacubexd/index.html; do
      test -s "target/ui/$page"
    done
    grep -q 'gatewaySocket' target/ui/config
    grep -Eq "^platform *= *$platform *$" manifest
    for exe in "$manager" target/server/mihomo; do file "$exe" | grep -q "$machine"; done
    echo "PASS $package layout"
    if [[ "$arch" != "$(uname -m)" ]]; then exit 0; fi
    cmd/install_init
    wizard_proxy_user=smoke wizard_proxy_pass="$(openssl rand -hex 16)" cmd/install_callback
    cmd/main start
    cmd/main status
    cmd/upgrade_init
    cmd/upgrade_callback
    cmd/main status
    curl -fsS --unix-socket target/app.sock -H 'X-Trim-Isadmin: true' -H 'X-Trim-Userid: 1000' http://localhost/app/miproxy/api/version
    wizard_data_action=delete cmd/uninstall_init
    cmd/uninstall_callback
    test ! -e var/config.yaml
    test ! -e etc/settings.json
    echo "PASS $arch packaged lifecycle"
  )
done
