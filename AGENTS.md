# AGENTS.md

这是一个快速搭建 singbox 节点的项目

## 开始工作前必读

- 技术栈见 [mise.toml](./mise.toml)
- 可用命令见 [justfile](./justfile)

## 部署流程

部署产物生成到 `target/{cluster}`，通过 nerdctl compose 在远端运行（不再使用 k0s）。

远端地址与生成时使用的环境变量（均不写入仓库）：

- `AIRPORT_SERVER` 远端 SSH 地址（默认 ssh 别名 `proxy-sg`；justfile 与 scripts 均通过环境变量注入）
- `VMESS_REMOTE_SERVER` 服务器 IP
- `VMESS_REMOTE_SECRET` vmess uuid
- `WIREGUARD_PRIVATE_KEY`
- `WIREGUARD_PEER_PUBLIC_KEY`

步骤：

1. 首次安装远端运行时（幂等，仅一次）：`just install-nerdctl`（按远端 `uname -m` 选择 nerdctl-full 的 `linux-amd64` 或 `linux-arm64` 包，缓存在 `.cache/nerdctl/`）
2. 生成 + 本地校验 + 同步：`just deploy proxy-sg`
   - 生成到 `target/proxy-sg`：`compose.yml`、`config/server.json`、`webroot/ui/{uuid}/sing-box.json`、`meta.json`
   - 架构只支持 `amd64` / `arm64`：默认按远端 `uname -m` 自动识别（当前远端为 arm64，以后换机器无需改代码），可用 `AIRPORT_ARCH=amd64 just generate proxy-sg` 显式覆盖
   - 架构写入 `meta.json`，并在 `compose.yml` 两个服务上显式声明 `platform: linux/{arch}`；`just check` 按该平台校验镜像，`just sync` 会校验目标架构与远端一致（不一致直接报错）
   - 每次生成自动分配新的端口段（默认从 30100 起，每版 +100），避免与旧版本冲突；也可用 `just generate proxy-sg 30100` 指定
   - 同步到远端 `/opt/airport/{cluster}-{portBase}`，不启停容器
3. 远端启停（自行操作）：
   - 启动：`ssh ${AIRPORT_SERVER:-proxy-sg} 'cd /opt/airport/proxy-sg-30100 && nerdctl compose -p proxy-sg-30100 up -d'`
   - 停止：`ssh ${AIRPORT_SERVER:-proxy-sg} 'cd /opt/airport/proxy-sg-30100 && nerdctl compose -p proxy-sg-30100 down'`
4. 新版本验证通过后，再停止旧版本（k0s 或旧 compose 项目），完成替换。

本地校验需要 docker；网络受限时可用 `SING_BOX_IMAGE=ghcr.nju.edu.cn/sagernet/sing-box:v1.14.12 just check proxy-sg` 指定镜像代理。

## 换机器重装的额外步骤

- 新机器先 `just install-nerdctl`，并确认 `iptables` 已安装（`apt-get install -y iptables`）与 `net.ipv4.ip_forward=1`，否则 `nerdctl compose up -d` 会报 `iptables: executable file not found`，或容器端口外部不可达
- 云安全组/防火墙需放行 `30100`(http 订阅)、`30101`、`30102`(vmess) TCP 入站；本机若有 TUN 代理，验证时用 `curl --interface en0` 直连，否则测出来的是代理链路的结果
- `just sync` 是覆盖写入：`config/server.json` 为单文件 bind mount，若其内容有变化必须 `nerdctl compose -p {project} up -d --force-recreate` 才生效（inode 变了）
- 换 uuid 后远端 `webroot/ui/` 会残留旧 uuid 目录（旧订阅仍可访问），同步后要手动删掉旧目录

## 客户端路由规则约定

直连/代理规则集中在 `pkg/stack/singbox.go` 的 `ClientConfig()`，新增一类域名要成对做三件事，缺一不可：

1. `singbox.RemoteRuleSet{Name: "geosite-xxx", Detour: "direct"}`（tag 前缀决定 sing-geosite / sing-geoip 的下载地址）
2. `singbox.DNSRule{Server: "dns-direct", RuleSets: ["geosite-xxx"]}`，位置必须在 `!geosite-cn` → `dns-proxy` 之前
3. `singbox.RouteRule{Outbound: "direct", RuleSets: ["geosite-xxx"]}`，位置必须在 `!geosite-cn && !geoip-cn` → `proxy` 之前

并在 `pkg/stack/compose_test.go` 补一条子测试断言：规则 outbound/server 正确、且先于 proxy 规则（参考 `apple direct` / `ollama direct`）。
当前直连：`geosite-cn`+`geoip-cn`、`geosite-apple`、`geosite-feishu`、ollama 域名，以及服务器自身 IP。
