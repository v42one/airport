package main

import (
	"cmp"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	goruntimedebug "runtime/debug"
	"strings"

	"github.com/v42one/airport/pkg/singbox"
	"github.com/v42one/airport/pkg/stack"
)

var singBoxVersion = func() string {
	if bi, ok := goruntimedebug.ReadBuildInfo(); ok {
		for _, dep := range bi.Deps {
			if dep.Path == "github.com/sagernet/sing-box" && dep.Version != "" && dep.Version != "(devel)" {
				return dep.Version
			}
		}
	}
	return "v1.14.0"
}()

func main() {
	clusterName := flag.String("cluster", "proxy-sg", "集群名")
	portBase := flag.Uint("port-base", uint(stack.DefaultPortBase), "端口段基准：http=base, vmess=base+1, backup=base+2")
	outDir := flag.String("out", "target", "生成目录根")
	serverName := flag.String("server-name", "", "节点名，默认取集群名后缀")
	arch := flag.String("arch", goruntime.GOARCH, "目标架构（amd64/arm64），默认按远端 uname 识别，可用 AIRPORT_ARCH 覆盖")
	flag.Parse()

	switch *arch {
	case "amd64", "arm64":
	default:
		fmt.Fprintf(os.Stderr, "unsupported arch: %s (only amd64/arm64 supported)\n", *arch)
		os.Exit(1)
	}

	base := uint16(*portBase)
	if *portBase > 65533 || *portBase < 1 {
		fmt.Fprintf(os.Stderr, "invalid port base: %d\n", *portBase)
		os.Exit(1)
	}

	server := cmp.Or(os.Getenv("VMESS_REMOTE_SERVER"), "127.0.0.1")
	secret := cmp.Or(os.Getenv("VMESS_REMOTE_SECRET"), "---")

	name := cmp.Or(*serverName, strings.TrimPrefix(*clusterName, "proxy-"))

	clt := &stack.Cluster{
		Name:     *clusterName,
		Arch:     *arch,
		PortBase: base,
		SingBox: &stack.SingBox{
			Version:    cmp.Or(os.Getenv("SINGBOX_VERSION"), singBoxVersion),
			ServerName: name,
			ServerIP:   server,
			VMess: &singbox.InboundVMess{
				Secret: secret,
			},
			Wireguard: &singbox.WireguardEndpoint{
				PrivateKey:    cmp.Or(os.Getenv("WIREGUARD_PRIVATE_KEY"), "---"),
				PeerPublicKey: cmp.Or(os.Getenv("WIREGUARD_PEER_PUBLIC_KEY"), "---"),
			},
		},
	}

	dir := filepath.Join(*outDir, *clusterName)
	if err := clt.ExportTo(dir); err != nil {
		fmt.Fprintf(os.Stderr, "export failed: %v\n", err)
		os.Exit(1)
	}

	meta := clt.Meta()
	fmt.Printf("generated %s\n", dir)
	fmt.Printf("  project:  %s\n", meta.Project)
	fmt.Printf("  arch:     %s (platform linux/%s)\n", meta.Arch, meta.Arch)
	fmt.Printf("  ports:    http=%d vmess=%d backup=%d\n", meta.Ports.HTTP, meta.Ports.VMess, meta.Ports.VMessBackup)
}
