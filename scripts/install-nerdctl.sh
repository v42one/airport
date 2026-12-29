#!/usr/bin/env bash
set -euo pipefail

server="${AIRPORT_SERVER:-proxy-sg}"
version="${NERDCTL_VERSION:-2.4.5}"
cache_dir=".cache/nerdctl"

arch="$(ssh "$server" 'uname -m')"
case "$arch" in
  x86_64|amd64) goarch=amd64 ;;
  aarch64|arm64) goarch=arm64 ;;
  *) echo "unsupported remote arch: $arch (only amd64/arm64 supported)" >&2; exit 1 ;;
esac
echo "==> remote arch: $arch (linux/$goarch)"

tarball="nerdctl-full-${version}-linux-${goarch}.tar.gz"
mkdir -p "$cache_dir"
if [[ ! -f "$cache_dir/$tarball" ]]; then
  echo "==> downloading $tarball"
  curl -fL --retry 3 -o "$cache_dir/$tarball" \
    "https://github.com/containerd/nerdctl/releases/download/v${version}/${tarball}"
fi

extract_dir="$cache_dir/extract-${version}-linux-${goarch}"
if [[ ! -d "$extract_dir" ]]; then
  echo "==> extracting $tarball"
  mkdir -p "$extract_dir"
  tar -C "$extract_dir" -xzf "$cache_dir/$tarball"
fi

# 只同步 root 模式 compose 需要的组件，避免上传整包
min_tarball="$cache_dir/nerdctl-runtime-${version}-linux-${goarch}.tar.gz"
if [[ ! -s "$min_tarball" ]]; then
  echo "==> packing runtime components"
  tar -C "$extract_dir" --format=ustar -czf "${min_tarball}.tmp" \
    bin/nerdctl bin/containerd bin/containerd-shim-runc-v2 bin/runc \
    lib/systemd/system/containerd.service \
    libexec/cni/bridge libexec/cni/portmap libexec/cni/firewall \
    libexec/cni/tuning libexec/cni/host-local libexec/cni/loopback libexec/cni/static
  mv "${min_tarball}.tmp" "$min_tarball"
fi

echo "==> uploading and extracting runtime on $server"
ssh -o ServerAliveInterval=15 "$server" "tar -C /usr/local -xzf -" < "$min_tarball"

echo "==> configuring containerd on $server"
ssh "$server" bash -s <<'REMOTE'
set -euo pipefail

install -D -m 0644 /usr/local/lib/systemd/system/containerd.service /etc/systemd/system/containerd.service

systemctl daemon-reload
systemctl enable containerd >/dev/null
if ! systemctl is-active --quiet containerd; then
  systemctl start containerd
fi
sleep 2

nerdctl version
nerdctl info >/dev/null
containerd --version
REMOTE
