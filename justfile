server := env("AIRPORT_SERVER", "proxy-sg")
remote_root := "/opt/airport"

fmt:
    go fmt ./...

test:
    go test --count=1 ./...

# 生成 target/{cluster}；port_base 为空时自动取下一个未占用端口段（默认从 30100 起）
generate cluster port_base="":
    #!/usr/bin/env bash
    set -euo pipefail
    base="{{ port_base }}"
    if [[ -z "$base" ]]; then
      base="$(AIRPORT_SERVER={{ server }} AIRPORT_REMOTE_ROOT={{ remote_root }} bash scripts/next-port-base.sh {{ cluster }})"
    fi
    arch="$(AIRPORT_SERVER={{ server }} bash scripts/target-arch.sh)"
    go run ./internal/cmd/gen --cluster {{ cluster }} --port-base "$base" --arch "$arch"

# 本地校验生成目录：compose 语法与 sing-box server/client 配置
check cluster:
    bash scripts/check.sh {{ cluster }}

# 同步 target/{cluster} 到远端版本目录 /opt/airport/{project}（只同步，不启停容器）
sync cluster:
    AIRPORT_SERVER={{ server }} AIRPORT_REMOTE_ROOT={{ remote_root }} bash scripts/sync.sh {{ cluster }}

# 生成 + 校验 + 同步（不启停容器）
deploy cluster port_base="":
    just generate {{ cluster }} {{ port_base }}
    just check {{ cluster }}
    just sync {{ cluster }}

# 首次安装 nerdctl + containerd 到远端（幂等）
install-nerdctl:
    AIRPORT_SERVER={{ server }} bash scripts/install-nerdctl.sh
