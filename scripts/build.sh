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
[[ "${EDITION:-standard}" == standard ]] || { echo "Only the standard edition is supported" >&2; exit 1; }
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
mv ./*.fpk "$out/miproxy-$version-standard-$1.fpk"
