#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
case "${1:-}" in
  x86_64) arch=amd64; platform=x86 ;;
  arm64) arch=arm64; platform=arm ;;
  *) echo 'usage: scripts/build.sh x86_64|arm64 [version]' >&2; exit 1 ;;
esac
version=${2:-$(awk '$1=="version"{print $3}' manifest)}
[[ "$version" =~ ^[0-9]+[.][0-9]+[.][0-9]+(-[a-zA-Z0-9.-]+)?$ ]]
edition=${EDITION:-standard}
case "$edition" in
  standard|tun) ;;
  *) echo "EDITION must be standard or tun" >&2; exit 1 ;;
esac
out=${OUT_DIR:-"$PWD/dist"}
mkdir -p "$out"
out=$(realpath "$out")
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
cp -R cmd config wizard manifest ICON*.PNG "$stage/"
mkdir -p "$stage/app/server"
cp -R app/data app/MIHOMO-LICENSE "$stage/app/"
mkdir "$stage/app/ui"
cp -R app/ui/{images,config,index.html,console.css,console.js,zashboard,metacubexd} "$stage/app/ui/"
sed -i "s|>MiProxy [0-9.]*<|>MiProxy $version<|" "$stage/app/ui/index.html"
install -m 0755 "app/server/$1/mihomo" "$stage/app/server/mihomo"
CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "$stage/app/server/manager" ./manager
if [[ $edition == tun ]]; then
  sed -i 's/"run-as": "package"/"run-as": "root"/' "$stage/config/privilege"
  sed -i 's/^display_name .*/display_name = MiProxy (TUN)/;s/^desc .*/desc = 本地测试版。安装或更新时使用 root 准备权限，仅向 mihomo 授予网络管理能力。管理服务使用普通包用户。/' "$stage/manifest"
  mv "$stage/app/server/manager" "$stage/app/server/manager-bin"
  digest=$(sha256sum "$stage/app/server/mihomo" | cut -d' ' -f1)
  CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w -X main.coreSHA=$digest" -o "$stage/cmd/local-prepare" ./scripts/local-prepare.go
  sed -i 's|^exec .*server/manager" |exec "$(dirname -- "$0")/local-entry.sh" |' "$stage"/cmd/{install_callback,upgrade_callback,main,config_callback,refresh_sub,uninstall_init}
  cp scripts/local-entry.sh "$stage/cmd/"
  cp scripts/local-upgrade-init.sh "$stage/cmd/upgrade_init"
  sed -i 's/标准版不申请网络管理权限。/本地版通过 root 初始化，仅向 mihomo 授予网络管理能力。/' "$stage"/wizard/{install,upgrade,config}
fi
find "$stage" -type d -exec chmod 755 {} +
find "$stage" -type f -exec chmod 644 {} +
chmod 755 "$stage"/cmd/* "$stage"/app/server/*
sed -i "s/^platform .*/platform = $platform/; s/^version .*/version = $version/" "$stage/manifest"
cd "$stage"
if [[ -n "${FNPACK_KEY:-}" && -n "${FNPACK_CERT:-}" ]]; then
  fnpack build --key "$FNPACK_KEY" --cert "$FNPACK_CERT"
else
  fnpack build --nosign
fi
mv ./*.fpk "$out/miproxy-$version-$edition-$1.fpk"
