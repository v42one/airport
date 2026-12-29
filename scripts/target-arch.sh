#!/usr/bin/env bash
set -euo pipefail

server="${AIRPORT_SERVER:-proxy-sg}"
mode="${1:-}"

# 只支持 amd64/arm64
normalize() {
  case "$1" in
    x86_64|amd64) echo amd64 ;;
    aarch64|arm64) echo arm64 ;;
    *) echo "unsupported arch: $1 (only amd64/arm64 supported)" >&2; return 1 ;;
  esac
}

if [[ "$mode" != "--remote" && -n "${AIRPORT_ARCH:-}" ]]; then
  normalize "$AIRPORT_ARCH"
  exit 0
fi

raw="$(ssh -o ConnectTimeout=5 "$server" 'uname -m')"
normalize "$raw"
