package doctor

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/awaleha/wg-messenger/internal/config"
	"github.com/awaleha/wg-messenger/internal/store"
)

func writeTestConfig(t *testing.T, ip string, listenPort int) (string, *config.Config) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	cfg := config.Default("alice", ip)
	cfg.Node.ListenPort = listenPort
	cfg.Store.Path = filepath.Join(dir, "messages.db")
	cfg.WireGuard.ConfigPath = filepath.Join(dir, "wg-msg0.conf")
	cfg.WireGuard.PrivateKeyPath = filepath.Join(dir, "private.key")
	if err := config.Write(path, cfg, false); err != nil {
		t.Fatalf("config.Write: %v", err)
	}
	return path, cfg
}

func statFile(path string) error {
	_, err := os.Stat(path)
	return err
}

func TestRunMissingConfig(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "missing.yaml")
	_, loadErr := config.Load(cfgPath)
	checks := Run(cfgPath, nil, loadErr, DefaultEnv())

	if len(checks) != 1 || checks[0].Status != StatusFail || !checks[0].Critical {
		t.Fatalf("checks = %+v", checks)
	}
	if ExitCode(checks) != 1 {
		t.Fatal("expected exit code 1 for missing config")
	}
	if !strings.Contains(checks[0].Fix, "wgmsg init") {
		t.Fatalf("fix = %q, want init hint", checks[0].Fix)
	}
}

func TestRunAllGreen(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	cfgPath, cfg := writeTestConfig(t, "127.0.0.1", port)
	if err := os.WriteFile(cfg.WGConfigPath(), []byte("[Interface]\n"), 0o600); err != nil {
		t.Fatalf("write wg config: %v", err)
	}

	env := Env{
		StatFile: statFile,
		LookupInterface: func(name string) ([]string, error) {
			if name != "wg-msg0" {
				return nil, errors.New("no such interface")
			}
			return []string{"127.0.0.1"}, nil
		},
		DialTimeout: net.DialTimeout,
	}
	checks := Run(cfgPath, cfg, nil, env)
	for _, c := range checks {
		if c.Status != StatusOK {
			t.Errorf("check %q = %s (%s), want OK", c.Name, c.Status, c.Detail)
		}
	}
	if ExitCode(checks) != 0 {
		t.Fatal("expected exit code 0")
	}
	out := Format(checks)
	for _, want := range []string{"Config file", "SQLite database", "WireGuard config", "WireGuard interface wg-msg0", "Daemon listening 127.0.0.1:", "OK"} {
		if !strings.Contains(out, want) {
			t.Fatalf("formatted output missing %q:\n%s", want, out)
		}
	}
}

func TestRunReportsCriticalFailures(t *testing.T) {
	cfgPath, cfg := writeTestConfig(t, "127.0.0.1", 1)
	env := Env{
		StatFile: statFile,
		LookupInterface: func(name string) ([]string, error) {
			return nil, errors.New("no such interface")
		},
		DialTimeout: func(network, addr string, timeout time.Duration) (net.Conn, error) {
			return nil, errors.New("connection refused")
		},
	}
	checks := Run(cfgPath, cfg, nil, env)
	if ExitCode(checks) != 1 {
		t.Fatal("expected exit code 1 when critical checks fail")
	}
	status := map[string]string{}
	for _, c := range checks {
		status[c.Name] = c.Status
	}
	for _, name := range []string{"WireGuard config", "WireGuard interface wg-msg0", "Local WireGuard IP 127.0.0.1", "Daemon listening 127.0.0.1:1"} {
		if status[name] != StatusFail {
			t.Errorf("check %q = %q, want FAIL", name, status[name])
		}
	}
	out := Format(checks)
	if !strings.Contains(out, "fix:") {
		t.Fatalf("expected fix hints in output:\n%s", out)
	}
}

func TestRunPeerWarningIsNonCritical(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	cfgPath, cfg := writeTestConfig(t, "127.0.0.1", port)
	if err := os.WriteFile(cfg.WGConfigPath(), []byte("[Interface]\n"), 0o600); err != nil {
		t.Fatalf("write wg config: %v", err)
	}
	st, err := store.Open(cfg.StorePath())
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	if err := st.AddPeer(store.PeerRecord{ID: "p1", Name: "bob", WGIP: "10.44.0.3", Port: 7777, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("AddPeer: %v", err)
	}
	st.Close()

	env := Env{
		StatFile:        statFile,
		LookupInterface: func(name string) ([]string, error) { return []string{"127.0.0.1"}, nil },
		DialTimeout: func(network, addr string, timeout time.Duration) (net.Conn, error) {
			if strings.HasPrefix(addr, "127.0.0.1:") {
				return net.DialTimeout(network, addr, timeout)
			}
			return nil, errors.New("connection refused")
		},
	}
	checks := Run(cfgPath, cfg, nil, env)
	if ExitCode(checks) != 0 {
		t.Fatal("an unreachable peer should not fail doctor")
	}
	found := false
	for _, c := range checks {
		if strings.HasPrefix(c.Name, "Peer bob") {
			found = true
			if c.Status != StatusWarn || c.Critical {
				t.Fatalf("peer check = %+v, want non-critical WARN", c)
			}
		}
	}
	if !found {
		t.Fatal("expected a Peer bob check")
	}
}
