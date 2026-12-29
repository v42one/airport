#!/usr/bin/env bash
set -euo pipefail

cluster="${1:?cluster required}"
server="${AIRPORT_SERVER:-proxy-sg}"
remote_root="${AIRPORT_REMOTE_ROOT:-/opt/airport}"
dir="target/${cluster}"

if [[ ! -f "$dir/meta.json" ]]; then
  echo "missing $dir/meta.json, run: just generate $cluster" >&2
  exit 1
fi

project="$(sed -n 's/.*"project": *"\([^"]*\)".*/\1/p' "$dir/meta.json" | head -1)"
if [[ -z "$project" ]]; then
  echo "cannot resolve project from $dir/meta.json" >&2
  exit 1
fi

meta_arch="$(sed -n 's/.*"arch": *"\([^"]*\)".*/\1/p' "$dir/meta.json" | head -1)"
if [[ "$meta_arch" != "amd64" && "$meta_arch" != "arm64" ]]; then
  echo "invalid or missing arch in $dir/meta.json: '${meta_arch}', regenerate with: just generate $cluster" >&2
  exit 1
fi
remote_arch="$(AIRPORT_SERVER="$server" bash scripts/target-arch.sh --remote)"
if [[ "$meta_arch" != "$remote_arch" && "${AIRPORT_ALLOW_ARCH_MISMATCH:-}" != "1" ]]; then
  echo "arch mismatch: generated for $meta_arch, remote $server is $remote_arch" >&2
  echo "regenerate with: AIRPORT_ARCH=$remote_arch just generate $cluster" >&2
  exit 1
fi

remote_dir="${remote_root}/${project}"

ssh "$server" "mkdir -p '$remote_dir'"
COPYFILE_DISABLE=1 tar -C "$dir" --format=ustar -cf - . | ssh "$server" "tar -C '$remote_dir' --no-same-owner -xpf -"

if ssh "$server" "command -v nerdctl >/dev/null 2>&1"; then
  ssh "$server" "cd '$remote_dir' && nerdctl compose -p '$project' config >/dev/null"
fi

cat <<EOF
synced: $server:$remote_dir

启动:
  ssh $server 'cd $remote_dir && nerdctl compose -p $project up -d'
状态:
  ssh $server 'cd $remote_dir && nerdctl compose -p $project ps'
日志:
  ssh $server 'cd $remote_dir && nerdctl compose -p $project logs -f'
停止:
  ssh $server 'cd $remote_dir && nerdctl compose -p $project down'
EOF
