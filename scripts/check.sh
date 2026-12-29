#!/usr/bin/env bash
set -euo pipefail

cluster="${1:?cluster required}"
dir="target/${cluster}"

if [[ ! -f "$dir/compose.yml" ]]; then
  echo "missing $dir/compose.yml, run: just generate $cluster" >&2
  exit 1
fi

version="$(sed -n 's/.*"singBoxVersion": *"\([^"]*\)".*/\1/p' "$dir/meta.json" | head -1)"
arch="$(sed -n 's/.*"arch": *"\([^"]*\)".*/\1/p' "$dir/meta.json" | head -1)"
if [[ "$arch" != "amd64" && "$arch" != "arm64" ]]; then
  echo "invalid or missing arch in $dir/meta.json: '${arch}', regenerate with: just generate $cluster" >&2
  exit 1
fi
platform="linux/${arch}"
# 默认使用生产镜像地址；本地网络受限时可用 SING_BOX_IMAGE 指定镜像代理
image="${SING_BOX_IMAGE:-ghcr.io/sagernet/sing-box:${version}}"

echo "==> validate compose.yml"
docker compose -f "$dir/compose.yml" config -q

echo "==> validate server config (${image}, ${platform})"
docker run --rm --platform "$platform" \
  -v "$PWD/$dir/config/server.json:/etc/sing-box/config.json:ro" \
  "$image" check -c /etc/sing-box/config.json

client_file="$(find "$dir/webroot/ui" -name sing-box.json | head -1)"
if [[ -z "$client_file" ]]; then
  echo "missing client config under $dir/webroot/ui" >&2
  exit 1
fi

echo "==> validate client config (${image}, ${platform})"
docker run --rm --platform "$platform" \
  -v "$PWD/$client_file:/etc/sing-box/client.json:ro" \
  "$image" check -c /etc/sing-box/client.json

echo "ok: $dir"
