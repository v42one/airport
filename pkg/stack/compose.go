package stack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"

	"github.com/v42one/airport/pkg/singbox"
)

// DefaultPortBase 默认端口段基准（沿用老版本端口：http=base, vmess=base+1, backup=base+2）。
const DefaultPortBase uint16 = 30100

// Ports 部署在宿主机上的端口：HTTP 为订阅服务端口，VMess/VMessBackup 为 sing-box 入站端口。
type Ports struct {
	HTTP        uint16 `json:"http"`
	VMess       uint16 `json:"vmess"`
	VMessBackup uint16 `json:"vmessBackup"`
}

func PortsFromBase(base uint16) Ports {
	return Ports{
		HTTP:        base,
		VMess:       base + 1,
		VMessBackup: base + 2,
	}
}

type Meta struct {
	Cluster        string `json:"cluster"`
	Project        string `json:"project"`
	Arch           string `json:"arch"`
	PortBase       uint16 `json:"portBase"`
	Ports          Ports  `json:"ports"`
	Server         string `json:"server"`
	SingBoxVersion string `json:"singBoxVersion"`
}

type Cluster struct {
	Name     string
	Arch     string
	PortBase uint16
	SingBox  *SingBox
}

func (c *Cluster) portBase() uint16 {
	if c.PortBase == 0 {
		return DefaultPortBase
	}
	return c.PortBase
}

func (c *Cluster) Ports() Ports {
	return PortsFromBase(c.portBase())
}

func (c *Cluster) Project() string {
	return fmt.Sprintf("%s-%d", c.Name, c.portBase())
}

func (c *Cluster) Meta() Meta {
	return Meta{
		Cluster:        c.Name,
		Project:        c.Project(),
		Arch:           c.Arch,
		PortBase:       c.portBase(),
		Ports:          c.Ports(),
		Server:         c.SingBox.ServerIP,
		SingBoxVersion: c.SingBox.Version,
	}
}

func (c *Cluster) singBox() *SingBox {
	s := *c.SingBox
	if c.SingBox.VMess != nil {
		vmess := *c.SingBox.VMess
		ports := c.Ports()
		vmess.ListenPort = ports.VMess
		vmess.ListenBackupPort = ports.VMessBackup
		s.VMess = &vmess
	}
	return &s
}

type composeFile struct {
	Services composeServices `yaml:"services"`
}

type composeServices struct {
	SingBox composeService `yaml:"sing-box"`
	Nginx   composeService `yaml:"nginx"`
}

type composeService struct {
	Image    string   `yaml:"image"`
	Platform string   `yaml:"platform,omitempty"`
	Restart  string   `yaml:"restart"`
	Command  []string `yaml:"command,omitempty"`
	Volumes  []string `yaml:"volumes"`
	Ports    []string `yaml:"ports"`
}

func (c *Cluster) compose() composeFile {
	s := c.singBox()
	ports := c.Ports()

	return composeFile{
		Services: composeServices{
			SingBox: composeService{
				Image:    "ghcr.io/sagernet/sing-box:" + s.Version,
				Platform: platform(c.Arch),
				Restart:  "unless-stopped",
				Command:  []string{"run", "-c", "/etc/sing-box/config.json"},
				Volumes: []string{
					"./config/server.json:/etc/sing-box/config.json:ro",
				},
				Ports: []string{
					fmt.Sprintf("%d:%d", ports.VMess, ports.VMess),
					fmt.Sprintf("%d:%d", ports.VMessBackup, ports.VMessBackup),
				},
			},
			Nginx: composeService{
				Image:    "docker.io/library/nginx:alpine",
				Platform: platform(c.Arch),
				Restart:  "unless-stopped",
				Volumes: []string{
					"./webroot:/usr/share/nginx/html:ro",
				},
				Ports: []string{
					fmt.Sprintf("%d:80", ports.HTTP),
				},
			},
		},
	}
}

func platform(arch string) string {
	return "linux/" + arch
}

// ExportTo 生成 target/{cluster} 目录，包含 compose.yml、sing-box 配置与元信息。
func (c *Cluster) ExportTo(dir string) error {
	if c.SingBox == nil || c.SingBox.VMess == nil {
		return fmt.Errorf("sing-box component is required")
	}
	if c.Arch == "" {
		return fmt.Errorf("target arch is required")
	}

	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	s := c.singBox()

	serverConfig, err := singbox.MarshalJSON(s.ServerConfig())
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, "config", "server.json"), serverConfig); err != nil {
		return err
	}

	clientConfig, err := singbox.MarshalJSON(s.ClientConfig())
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, "webroot", "ui", s.VMess.Secret, "sing-box.json"), clientConfig); err != nil {
		return err
	}

	composeYaml := bytes.NewBuffer(nil)
	enc := yaml.NewEncoder(composeYaml)
	enc.SetIndent(2)
	if err := enc.Encode(c.compose()); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, "compose.yml"), composeYaml.Bytes()); err != nil {
		return err
	}

	meta, err := json.MarshalIndent(c.Meta(), "", "  ")
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, "meta.json"), append(meta, '\n')); err != nil {
		return err
	}

	return nil
}

func writeFile(filename string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		return err
	}
	return os.WriteFile(filename, data, 0o644)
}
