package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteAndLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "config.yaml")

	cfg := Default("alice", "10.44.0.2")
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
	if err := Write(path, cfg, false); err != nil {
		t.Fatalf("Write: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("config perm = %o, want 0600", perm)
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("stat config dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Fatalf("config dir perm = %o, want 0700", perm)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Node.Name != "alice" || loaded.Node.WGIP != "10.44.0.2" {
		t.Fatalf("unexpected node: %+v", loaded.Node)
	}
	if loaded.Node.WGInterface != DefaultInterface || loaded.Node.ListenPort != DefaultListenPort {
		t.Fatalf("unexpected node defaults: %+v", loaded.Node)
	}
	if loaded.WireGuard.ListenPort != DefaultWGListenPort || loaded.WireGuard.Keepalive != DefaultKeepalive {
		t.Fatalf("unexpected wireguard defaults: %+v", loaded.WireGuard)
	}
	if strings.HasPrefix(loaded.StorePath(), "~") || strings.HasPrefix(loaded.WGConfigPath(), "~") || strings.HasPrefix(loaded.PrivateKeyPath(), "~") {
		t.Fatalf("paths were not expanded: %q %q %q", loaded.StorePath(), loaded.WGConfigPath(), loaded.PrivateKeyPath())
	}
}

func TestWriteRefusesOverwriteWithoutForce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := Write(path, Default("alice", "10.44.0.2"), false); err != nil {
		t.Fatalf("first Write: %v", err)
	}
	if err := Write(path, Default("bob", "10.44.0.3"), false); err == nil {
		t.Fatal("expected overwrite refusal without --force")
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Node.Name != "alice" {
		t.Fatalf("config changed without --force: %q", loaded.Node.Name)
	}
	if err := Write(path, Default("bob", "10.44.0.3"), true); err != nil {
		t.Fatalf("Write with force: %v", err)
	}
	loaded, err = Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Node.Name != "bob" || loaded.Node.WGIP != "10.44.0.3" {
		t.Fatalf("force write did not apply: %+v", loaded.Node)
	}
}

func TestLoadFillsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	minimal := "node:\n  name: alice\n  wg_ip: 10.44.0.2\n"
	if err := os.WriteFile(path, []byte(minimal), 0o600); err != nil {
		t.Fatalf("write minimal config: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Node.WGInterface != DefaultInterface || loaded.Node.ListenPort != DefaultListenPort {
		t.Fatalf("node defaults not applied: %+v", loaded.Node)
	}
	if loaded.WireGuard.ListenPort != DefaultWGListenPort || loaded.WireGuard.Keepalive != DefaultKeepalive {
		t.Fatalf("wireguard defaults not applied: %+v", loaded.WireGuard)
	}
	if loaded.Store.Path == "" || loaded.WireGuard.ConfigPath == "" || loaded.WireGuard.PrivateKeyPath == "" {
		t.Fatalf("paths not defaulted: %+v", loaded)
	}
}

func TestLoadMissingConfig(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err == nil {
		t.Fatal("expected error for missing config")
	}
	if !strings.Contains(err.Error(), "wgmsg init") {
		t.Fatalf("error = %q, want init hint", err)
	}
}

func TestValidateRejectsBadValues(t *testing.T) {
	cases := map[string]func(*Config){
		"empty name":     func(c *Config) { c.Node.Name = "" },
		"space in name":  func(c *Config) { c.Node.Name = "bad name" },
		"bad ip":         func(c *Config) { c.Node.WGIP = "not-an-ip" },
		"bad listen":     func(c *Config) { c.Node.ListenPort = 70000 },
		"empty iface":    func(c *Config) { c.Node.WGInterface = "" },
		"long iface":     func(c *Config) { c.Node.WGInterface = "this-name-is-too-long" },
		"bad wg port":    func(c *Config) { c.WireGuard.ListenPort = 0 },
		"bad endpoint":   func(c *Config) { c.WireGuard.Endpoint = "no-port" },
		"bad allowed ip": func(c *Config) { c.WireGuard.AllowedIPs = "10.44.0.0" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := Default("alice", "10.44.0.2")
			mutate(cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestExpandPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	if got := ExpandPath("~/x/y"); got != filepath.Join(home, "x", "y") {
		t.Fatalf("ExpandPath(~/x/y) = %q", got)
	}
	if got := ExpandPath("/abs/path"); got != "/abs/path" {
		t.Fatalf("ExpandPath(/abs/path) = %q", got)
	}
}
