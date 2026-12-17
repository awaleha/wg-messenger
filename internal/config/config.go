package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	DefaultInterface    = "wg-msg0"
	DefaultListenPort   = 7777
	DefaultWGListenPort = 51820
	DefaultKeepalive    = 25
	configSubdir        = "wg-messenger"
)

// Config is the persistent node configuration stored in config.yaml.
type Config struct {
	Node      Node      `yaml:"node"`
	Store     Store     `yaml:"store"`
	WireGuard WireGuard `yaml:"wireguard"`
}

type Node struct {
	Name        string `yaml:"name"`
	WGInterface string `yaml:"wg_interface"`
	WGIP        string `yaml:"wg_ip"`
	ListenPort  int    `yaml:"listen_port"`
}

type Store struct {
	Path string `yaml:"path"`
}

type WireGuard struct {
	ConfigPath     string `yaml:"config_path"`
	PrivateKeyPath string `yaml:"private_key_path,omitempty"`
	ListenPort     int    `yaml:"listen_port,omitempty"`
	Endpoint       string `yaml:"endpoint,omitempty"`
	AllowedIPs     string `yaml:"allowed_ips,omitempty"`
	Keepalive      int    `yaml:"keepalive,omitempty"`
}

// DefaultPath returns WGMSG_CONFIG when set, otherwise ~/.config/wg-messenger/config.yaml.
func DefaultPath() string {
	if p := os.Getenv("WGMSG_CONFIG"); p != "" {
		return ExpandPath(p)
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".", configSubdir, "config.yaml")
	}
	return filepath.Join(home, ".config", configSubdir, "config.yaml")
}

// ExpandPath expands a leading "~" to the current user's home directory.
func ExpandPath(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return p
		}
		if p == "~" {
			return home
		}
		return filepath.Join(home, p[2:])
	}
	return p
}

// Default returns a config with all defaults filled in for a node name and WireGuard IP.
func Default(name, ip string) *Config {
	return &Config{
		Node: Node{
			Name:        strings.TrimSpace(name),
			WGInterface: DefaultInterface,
			WGIP:        strings.TrimSpace(ip),
			ListenPort:  DefaultListenPort,
		},
		Store: Store{Path: "~/.local/share/wg-messenger/messages.db"},
		WireGuard: WireGuard{
			ConfigPath:     "~/.config/wg-messenger/wg-msg0.conf",
			PrivateKeyPath: "~/.config/wg-messenger/private.key",
			ListenPort:     DefaultWGListenPort,
			Keepalive:      DefaultKeepalive,
		},
	}
}

// Write validates cfg and writes it to path with 0600 permissions.
// It refuses to overwrite an existing file unless force is true.
func Write(path string, cfg *Config, force bool) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	path = ExpandPath(path)
	if _, err := os.Stat(path); err == nil && !force {
		return fmt.Errorf("config already exists at %s (use --force to overwrite)", path)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	// WriteFile leaves an existing file's mode alone; tighten it explicitly.
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("set config permissions: %w", err)
	}
	return nil
}

// Load reads, applies defaults to, and validates the config at path (DefaultPath when empty).
func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultPath()
	}
	path = ExpandPath(path)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no config at %s; run `wgmsg init --name <name> --ip <wg-ip>`", path)
		}
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Node.WGInterface == "" {
		c.Node.WGInterface = DefaultInterface
	}
	if c.Node.ListenPort == 0 {
		c.Node.ListenPort = DefaultListenPort
	}
	if c.Store.Path == "" {
		c.Store.Path = "~/.local/share/wg-messenger/messages.db"
	}
	if c.WireGuard.ConfigPath == "" {
		c.WireGuard.ConfigPath = "~/.config/wg-messenger/" + c.Node.WGInterface + ".conf"
	}
	if c.WireGuard.PrivateKeyPath == "" {
		c.WireGuard.PrivateKeyPath = "~/.config/wg-messenger/private.key"
	}
	if c.WireGuard.ListenPort == 0 {
		c.WireGuard.ListenPort = DefaultWGListenPort
	}
	if c.WireGuard.Keepalive == 0 {
		c.WireGuard.Keepalive = DefaultKeepalive
	}
}

// Validate checks required fields and value formats.
func (c *Config) Validate() error {
	if err := ValidateNodeName(c.Node.Name); err != nil {
		return err
	}
	if err := ValidateIP(c.Node.WGIP); err != nil {
		return fmt.Errorf("node.wg_ip: %w", err)
	}
	if err := ValidatePort(c.Node.ListenPort); err != nil {
		return fmt.Errorf("node.listen_port: %w", err)
	}
	if err := ValidateInterfaceName(c.Node.WGInterface); err != nil {
		return fmt.Errorf("node.wg_interface: %w", err)
	}
	if err := ValidatePort(c.WireGuard.ListenPort); err != nil {
		return fmt.Errorf("wireguard.listen_port: %w", err)
	}
	if c.WireGuard.Keepalive < 0 || c.WireGuard.Keepalive > 65535 {
		return errors.New("wireguard.keepalive: must be between 0 and 65535")
	}
	if c.WireGuard.Endpoint != "" {
		if err := ValidateEndpoint(c.WireGuard.Endpoint); err != nil {
			return fmt.Errorf("wireguard.endpoint: %w", err)
		}
	}
	if c.WireGuard.AllowedIPs != "" {
		if _, _, err := net.ParseCIDR(c.WireGuard.AllowedIPs); err != nil {
			return fmt.Errorf("wireguard.allowed_ips: %w", err)
		}
	}
	return nil
}

func ValidateNodeName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("node.name is required")
	}
	if len(name) > 64 {
		return errors.New("node.name is too long (max 64)")
	}
	if strings.ContainsAny(name, " \t\r\n") {
		return errors.New("node.name must not contain whitespace")
	}
	return nil
}

func ValidateIP(ip string) error {
	if net.ParseIP(strings.TrimSpace(ip)) == nil {
		return fmt.Errorf("invalid IP address %q", ip)
	}
	return nil
}

func ValidatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("port %d out of range (1-65535)", port)
	}
	return nil
}

func ValidateInterfaceName(name string) error {
	if name == "" {
		return errors.New("interface name is required")
	}
	if len(name) > 15 {
		return fmt.Errorf("interface name %q is too long (max 15)", name)
	}
	if strings.ContainsAny(name, " \t\r\n/") {
		return fmt.Errorf("interface name %q contains invalid characters", name)
	}
	return nil
}

func ValidateEndpoint(endpoint string) error {
	host, portStr, err := net.SplitHostPort(endpoint)
	if err != nil {
		return fmt.Errorf("invalid endpoint %q: expected host:port", endpoint)
	}
	if strings.TrimSpace(host) == "" {
		return fmt.Errorf("invalid endpoint %q: host is required", endpoint)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return fmt.Errorf("invalid endpoint %q: bad port", endpoint)
	}
	return ValidatePort(port)
}

// StorePath returns the expanded message database path.
func (c *Config) StorePath() string { return ExpandPath(c.Store.Path) }

// WGConfigPath returns the expanded WireGuard config path.
func (c *Config) WGConfigPath() string { return ExpandPath(c.WireGuard.ConfigPath) }

// PrivateKeyPath returns the expanded private key path.
func (c *Config) PrivateKeyPath() string { return ExpandPath(c.WireGuard.PrivateKeyPath) }
