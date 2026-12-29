package stack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	"go.yaml.in/yaml/v3"

	"github.com/v42one/airport/pkg/singbox"
)

func testCluster(arch string) *Cluster {
	return &Cluster{
		Name:     "proxy-sg",
		Arch:     arch,
		PortBase: DefaultPortBase,
		SingBox: &SingBox{
			Version:    "v1.14.0",
			ServerName: "sg",
			ServerIP:   "127.0.0.1",
			VMess: &singbox.InboundVMess{
				Secret: "test-secret",
			},
			Wireguard: &singbox.WireguardEndpoint{
				PrivateKey:    "---",
				PeerPublicKey: "---",
			},
		},
	}
}

func TestExportTo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "proxy-sg")
	clt := testCluster("arm64")
	if err := clt.ExportTo(dir); err != nil {
		t.Fatal(err)
	}

	for _, f := range []string{
		"compose.yml",
		"meta.json",
		"config/server.json",
		"webroot/ui/test-secret/sing-box.json",
	} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Fatalf("missing generated file %s: %v", f, err)
		}
	}

	t.Run("amd64", func(t *testing.T) {
		amd64Dir := filepath.Join(t.TempDir(), "proxy-sg")
		if err := testCluster("amd64").ExportTo(amd64Dir); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(amd64Dir, "compose.yml"))
		if err != nil {
			t.Fatal(err)
		}
		var cf composeFile
		if err := yaml.Unmarshal(data, &cf); err != nil {
			t.Fatal(err)
		}
		if cf.Services.SingBox.Platform != "linux/amd64" || cf.Services.Nginx.Platform != "linux/amd64" {
			t.Fatalf("unexpected platforms: %q %q", cf.Services.SingBox.Platform, cf.Services.Nginx.Platform)
		}
		metaRaw, err := os.ReadFile(filepath.Join(amd64Dir, "meta.json"))
		if err != nil {
			t.Fatal(err)
		}
		var meta Meta
		if err := json.Unmarshal(metaRaw, &meta); err != nil {
			t.Fatal(err)
		}
		if meta.Arch != "amd64" {
			t.Fatalf("unexpected arch: %s", meta.Arch)
		}
	})

	t.Run("meta", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if err != nil {
			t.Fatal(err)
		}
		var meta Meta
		if err := json.Unmarshal(data, &meta); err != nil {
			t.Fatal(err)
		}
		if meta.Project != "proxy-sg-30100" {
			t.Fatalf("unexpected project: %s", meta.Project)
		}
		if meta.Arch != "arm64" {
			t.Fatalf("unexpected arch: %s", meta.Arch)
		}
		want := Ports{HTTP: 30100, VMess: 30101, VMessBackup: 30102}
		if meta.Ports != want {
			t.Fatalf("unexpected ports: %+v", meta.Ports)
		}
	})

	t.Run("compose", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(dir, "compose.yml"))
		if err != nil {
			t.Fatal(err)
		}
		var cf composeFile
		if err := yaml.Unmarshal(data, &cf); err != nil {
			t.Fatal(err)
		}
		if cf.Services.SingBox.Image != "ghcr.io/sagernet/sing-box:v1.14.0" {
			t.Fatalf("unexpected sing-box image: %s", cf.Services.SingBox.Image)
		}
		if cf.Services.SingBox.Platform != "linux/arm64" || cf.Services.Nginx.Platform != "linux/arm64" {
			t.Fatalf("unexpected platforms: %q %q", cf.Services.SingBox.Platform, cf.Services.Nginx.Platform)
		}
		wantPorts := []string{"30101:30101", "30102:30102"}
		if len(cf.Services.SingBox.Ports) != 2 || cf.Services.SingBox.Ports[0] != wantPorts[0] || cf.Services.SingBox.Ports[1] != wantPorts[1] {
			t.Fatalf("unexpected sing-box ports: %v", cf.Services.SingBox.Ports)
		}
		if len(cf.Services.Nginx.Ports) != 1 || cf.Services.Nginx.Ports[0] != "30100:80" {
			t.Fatalf("unexpected nginx ports: %v", cf.Services.Nginx.Ports)
		}
	})

	t.Run("server config", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(dir, "config/server.json"))
		if err != nil {
			t.Fatal(err)
		}
		var partial struct {
			Inbounds []struct {
				Type       string `json:"type"`
				ListenPort uint16 `json:"listen_port"`
			} `json:"inbounds"`
		}
		if err := json.Unmarshal(data, &partial); err != nil {
			t.Fatal(err)
		}
		var ports []uint16
		for _, inbound := range partial.Inbounds {
			if inbound.Type == "vmess" {
				ports = append(ports, inbound.ListenPort)
			}
		}
		if len(ports) != 2 || ports[0] != 30101 || ports[1] != 30102 {
			t.Fatalf("unexpected inbound ports: %v", ports)
		}
	})

	t.Run("client config", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(dir, "webroot/ui/test-secret/sing-box.json"))
		if err != nil {
			t.Fatal(err)
		}
		var partial struct {
			Outbounds []struct {
				Type       string `json:"type"`
				ServerPort uint16 `json:"server_port"`
			} `json:"outbounds"`
		}
		if err := json.Unmarshal(data, &partial); err != nil {
			t.Fatal(err)
		}
		var ports []uint16
		for _, outbound := range partial.Outbounds {
			if outbound.Type == "vmess" {
				ports = append(ports, outbound.ServerPort)
			}
		}
		if len(ports) != 2 || ports[0] != 30101 || ports[1] != 30102 {
			t.Fatalf("unexpected outbound ports: %v", ports)
		}
	})

	t.Run("ollama direct", func(t *testing.T) {
		data, err := os.ReadFile(filepath.Join(dir, "webroot/ui/test-secret/sing-box.json"))
		if err != nil {
			t.Fatal(err)
		}
		type logicalRule struct {
			RuleSet json.RawMessage `json:"rule_set"`
			Invert  bool            `json:"invert"`
		}
		var partial struct {
			DNS struct {
				Rules []struct {
					DomainSuffix []string      `json:"domain_suffix"`
					Server       string        `json:"server"`
					Rules        []logicalRule `json:"rules"`
				} `json:"rules"`
			} `json:"dns"`
			Route struct {
				Rules []struct {
					DomainSuffix []string      `json:"domain_suffix"`
					Outbound     string        `json:"outbound"`
					Rules        []logicalRule `json:"rules"`
				} `json:"rules"`
			} `json:"route"`
		}
		if err := json.Unmarshal(data, &partial); err != nil {
			t.Fatal(err)
		}

		hasAllOllama := func(domains []string) bool {
			var hasCom, hasAI bool
			for _, d := range domains {
				switch d {
				case "ollama.com":
					hasCom = true
				case "ollama.ai":
					hasAI = true
				}
			}
			return hasCom && hasAI
		}
		hasInvertGeositeCN := func(rules []logicalRule) bool {
			for _, r := range rules {
				if r.Invert && strings.Contains(string(r.RuleSet), "geosite-cn") {
					return true
				}
			}
			return false
		}

		routeIdx, routeProxyIdx := -1, -1
		for i, r := range partial.Route.Rules {
			if hasAllOllama(r.DomainSuffix) {
				if r.Outbound != "direct" {
					t.Fatalf("ollama route rule outbound = %q, want direct", r.Outbound)
				}
				routeIdx = i
			}
			if r.Outbound == "proxy" && hasInvertGeositeCN(r.Rules) && routeProxyIdx == -1 {
				routeProxyIdx = i
			}
		}
		if routeIdx < 0 {
			t.Fatal("missing ollama direct route rule")
		}
		if routeProxyIdx >= 0 && routeIdx > routeProxyIdx {
			t.Fatalf("ollama route rule (%d) must be before proxy rule (%d)", routeIdx, routeProxyIdx)
		}

		dnsIdx, dnsProxyIdx := -1, -1
		for i, r := range partial.DNS.Rules {
			if hasAllOllama(r.DomainSuffix) {
				if r.Server != "dns-direct" {
					t.Fatalf("ollama dns rule server = %q, want dns-direct", r.Server)
				}
				dnsIdx = i
			}
			if r.Server == "dns-proxy" && hasInvertGeositeCN(r.Rules) && dnsProxyIdx == -1 {
				dnsProxyIdx = i
			}
		}
		if dnsIdx < 0 {
			t.Fatal("missing ollama direct dns rule")
		}
		if dnsProxyIdx >= 0 && dnsIdx > dnsProxyIdx {
			t.Fatalf("ollama dns rule (%d) must be before dns-proxy rule (%d)", dnsIdx, dnsProxyIdx)
		}
	})

	t.Run("remote rule set http client", func(t *testing.T) {
		t.Run("apple direct", func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, "webroot/ui/test-secret/sing-box.json"))
			if err != nil {
				t.Fatal(err)
			}
			type logicalRule struct {
				RuleSet json.RawMessage `json:"rule_set"`
				Invert  bool            `json:"invert"`
			}
			var partial struct {
				DNS struct {
					Rules []struct {
						Server string        `json:"server"`
						Rules  []logicalRule `json:"rules"`
					} `json:"rules"`
				} `json:"dns"`
				Route struct {
					Rules []struct {
						Outbound string        `json:"outbound"`
						Rules    []logicalRule `json:"rules"`
					} `json:"rules"`
					RuleSet []option.RuleSet `json:"rule_set"`
				} `json:"route"`
			}
			if err := json.Unmarshal(data, &partial); err != nil {
				t.Fatal(err)
			}

			hasApple := func(rules []logicalRule) bool {
				for _, r := range rules {
					if !r.Invert && strings.Contains(string(r.RuleSet), "geosite-apple") {
						return true
					}
				}
				return false
			}
			hasInvertGeositeCN := func(rules []logicalRule) bool {
				for _, r := range rules {
					if r.Invert && strings.Contains(string(r.RuleSet), "geosite-cn") {
						return true
					}
				}
				return false
			}

			routeIdx, routeProxyIdx := -1, -1
			for i, r := range partial.Route.Rules {
				if hasApple(r.Rules) && routeIdx == -1 {
					if r.Outbound != "direct" {
						t.Fatalf("geosite-apple route rule outbound = %q, want direct", r.Outbound)
					}
					routeIdx = i
				}
				if r.Outbound == "proxy" && hasInvertGeositeCN(r.Rules) && routeProxyIdx == -1 {
					routeProxyIdx = i
				}
			}
			if routeIdx < 0 {
				t.Fatal("missing geosite-apple direct route rule")
			}
			if routeProxyIdx >= 0 && routeIdx > routeProxyIdx {
				t.Fatalf("geosite-apple route rule (%d) must be before proxy rule (%d)", routeIdx, routeProxyIdx)
			}

			dnsIdx, dnsProxyIdx := -1, -1
			for i, r := range partial.DNS.Rules {
				if hasApple(r.Rules) && dnsIdx == -1 {
					if r.Server != "dns-direct" {
						t.Fatalf("geosite-apple dns rule server = %q, want dns-direct", r.Server)
					}
					dnsIdx = i
				}
				if r.Server == "dns-proxy" && hasInvertGeositeCN(r.Rules) && dnsProxyIdx == -1 {
					dnsProxyIdx = i
				}
			}
			if dnsIdx < 0 {
				t.Fatal("missing geosite-apple direct dns rule")
			}
			if dnsProxyIdx >= 0 && dnsIdx > dnsProxyIdx {
				t.Fatalf("geosite-apple dns rule (%d) must be before dns-proxy rule (%d)", dnsIdx, dnsProxyIdx)
			}

			var hasRuleSet bool
			for _, rs := range partial.Route.RuleSet {
				for _, tag := range rs.Tag {
					if tag == "geosite-apple" {
						hasRuleSet = true
					}
				}
			}
			if !hasRuleSet {
				t.Fatal("missing geosite-apple remote rule_set")
			}
		})

		for _, f := range []string{"config/server.json", "webroot/ui/test-secret/sing-box.json"} {
			data, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				t.Fatal(err)
			}
			var partial struct {
				Route struct {
					RuleSet []option.RuleSet `json:"rule_set"`
				} `json:"route"`
			}
			if err := singjson.Unmarshal(data, &partial); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			for _, rs := range partial.Route.RuleSet {
				if rs.Type != "remote" {
					continue
				}
				if rs.RemoteOptions.HTTPClient == nil || rs.RemoteOptions.HTTPClient.Detour == "" {
					t.Fatalf("%s: rule-set %v missing http_client detour", f, rs.Tag)
				}
			}
		}
	})
}
