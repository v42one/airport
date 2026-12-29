#!/usr/bin/env bash
set -euo pipefail

cluster="${1:?cluster required}"
server="${AIRPORT_SERVER:-proxy-sg}"
remote_root="${AIRPORT_REMOTE_ROOT:-/opt/airport}"
min_base="${AIRPORT_MIN_PORT_BASE:-30100}"
step="${AIRPORT_PORT_STEP:-100}"

max_base="$((min_base - step))"

# 远端已同步的版本目录：{cluster}-{portBase}
remote_list="$(ssh -o ConnectTimeout=5 "$server" "ls -1 '$remote_root' 2>/dev/null || true" 2>/dev/null || true)"
while read -r name; do
  [[ -n "$name" ]] || continue
  if [[ "$name" =~ ^${cluster}-([0-9]+)$ ]]; then
    base="${BASH_REMATCH[1]}"
    if (( base > max_base )); then max_base="$base"; fi
  fi
done <<< "$remote_list"

# 本地已生成的版本记录
for f in target/*/meta.json; do
  [[ -f "$f" ]] || continue
  base="$(sed -n 's/.*"portBase": *\([0-9]*\).*/\1/p' "$f" | head -1)"
  if [[ -n "$base" ]] && (( base > max_base )); then max_base="$base"; fi
done

echo "$((max_base + step))"
