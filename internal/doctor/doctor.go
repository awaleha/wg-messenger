package doctor

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/awaleha/wg-messenger/internal/config"
	"github.com/awaleha/wg-messenger/internal/store"
)

const (
	StatusOK   = "OK"
	StatusWarn = "WARN"
	StatusFail = "FAIL"
)

const dialTimeout = 500 * time.Millisecond

// Check is one diagnostic line.
type Check struct {
	Name     string
	Status   string
	Detail   string
	Fix      string
	Critical bool
}

// Env lets tests substitute filesystem and network lookups.
type Env struct {
	StatFile        func(path string) error
	LookupInterface func(name string) ([]string, error)
	DialTimeout     func(network, addr string, timeout time.Duration) (net.Conn, error)
}

// DefaultEnv uses the real OS and network.
func DefaultEnv() Env {
	return Env{
		StatFile: func(path string) error {
			_, err := os.Stat(path)
			return err
		},
		LookupInterface: func(name string) ([]string, error) {
			iface, err := net.InterfaceByName(name)
			if err != nil {
				return nil, err
			}
			addrs, err := iface.Addrs()
			if err != nil {
				return nil, err
			}
			var ips []string
			for _, a := range addrs {
				ip, _, err := net.ParseCIDR(a.String())
				if err != nil {
					ip = net.ParseIP(a.String())
				}
				if ip != nil {
					ips = append(ips, ip.String())
				}
			}
			return ips, nil
		},
		DialTimeout: net.DialTimeout,
	}
}

func (e Env) withDefaults() Env {
	d := DefaultEnv()
	if e.StatFile == nil {
		e.StatFile = d.StatFile
	}
	if e.LookupInterface == nil {
		e.LookupInterface = d.LookupInterface
	}
	if e.DialTimeout == nil {
		e.DialTimeout = d.DialTimeout
	}
	return e
}

// Run performs all checks against cfg. When loadErr is non-nil the config could
// not be loaded and only the config check is reported.
func Run(cfgPath string, cfg *config.Config, loadErr error, env Env) []Check {
	env = env.withDefaults()

	if loadErr != nil || cfg == nil {
		detail := cfgPath
		if loadErr != nil {
			detail = fmt.Sprintf("%s: %v", cfgPath, loadErr)
		}
		return []Check{{
			Name:     "Config file",
			Status:   StatusFail,
			Detail:   detail,
			Fix:      "run `wgmsg init --name <name> --ip <wg-ip>`",
			Critical: true,
		}}
	}

	var checks []Check

	// 1. Config file exists.
	if err := env.StatFile(cfgPath); err != nil {
		checks = append(checks, Check{
			Name: "Config file", Status: StatusFail, Detail: err.Error(), Critical: true,
			Fix: "run `wgmsg init --name <name> --ip <wg-ip>`",
		})
	} else {
		checks = append(checks, Check{Name: "Config file", Status: StatusOK, Detail: cfgPath})
	}

	// 2. SQLite database reachable (opens and runs migrations).
	st, dbErr := store.Open(cfg.StorePath())
	if dbErr != nil {
		checks = append(checks, Check{
			Name: "SQLite database", Status: StatusFail, Detail: dbErr.Error(), Critical: true,
			Fix: fmt.Sprintf("make sure %s is writable, then run `wgmsg init`", cfg.StorePath()),
		})
	} else {
		checks = append(checks, Check{Name: "SQLite database", Status: StatusOK, Detail: cfg.StorePath()})
	}

	// 3. WireGuard config exists.
	wgPath := cfg.WGConfigPath()
	if err := env.StatFile(wgPath); err != nil {
		checks = append(checks, Check{
			Name: "WireGuard config", Status: StatusFail, Detail: err.Error(), Critical: true,
			Fix: "run `wgmsg wg keygen` then `wgmsg wg genconf`",
		})
	} else {
		checks = append(checks, Check{Name: "WireGuard config", Status: StatusOK, Detail: wgPath})
	}

	// 4 + 5. WireGuard interface exists and carries the expected IP.
	ips, ifErr := env.LookupInterface(cfg.Node.WGInterface)
	ifaceCheck := fmt.Sprintf("WireGuard interface %s", cfg.Node.WGInterface)
	ipCheck := fmt.Sprintf("Local WireGuard IP %s", cfg.Node.WGIP)
	if ifErr != nil {
		checks = append(checks,
			Check{
				Name: ifaceCheck, Status: StatusFail, Detail: ifErr.Error(), Critical: true,
				Fix: fmt.Sprintf("bring it up: `wgmsg up` (or `wg-quick up %s`)", wgPath),
			},
			Check{
				Name: ipCheck, Status: StatusFail, Detail: "interface missing", Critical: true,
				Fix: "bring the WireGuard interface up first",
			},
		)
	} else {
		checks = append(checks, Check{Name: ifaceCheck, Status: StatusOK})
		if containsIP(ips, cfg.Node.WGIP) {
			checks = append(checks, Check{Name: ipCheck, Status: StatusOK})
		} else {
			detail := "no addresses assigned"
			if len(ips) > 0 {
				detail = "assigned: " + strings.Join(ips, ", ")
			}
			checks = append(checks, Check{
				Name: ipCheck, Status: StatusFail, Detail: detail, Critical: true,
				Fix: fmt.Sprintf("regenerate with `wgmsg wg genconf` and `wgmsg up`, or add it: `ip addr add %s/32 dev %s`", cfg.Node.WGIP, cfg.Node.WGInterface),
			})
		}
	}

	// 6. Daemon port reachable on the WireGuard IP.
	daemonAddr := net.JoinHostPort(cfg.Node.WGIP, strconv.Itoa(cfg.Node.ListenPort))
	daemonCheck := fmt.Sprintf("Daemon listening %s", daemonAddr)
	if err := probe(env, daemonAddr); err != nil {
		checks = append(checks, Check{
			Name: daemonCheck, Status: StatusFail, Detail: err.Error(), Critical: true,
			Fix: "start the daemon: `wgmsg daemon`",
		})
	} else {
		checks = append(checks, Check{Name: daemonCheck, Status: StatusOK})
	}

	// 7. Known peers reachable (non-critical: an offline peer is a warning).
	if st != nil {
		defer st.Close()
		peerRecs, err := st.ListPeers()
		if err != nil {
			checks = append(checks, Check{
				Name: "Peer registry", Status: StatusWarn, Detail: err.Error(),
				Fix: "check the SQLite database",
			})
		} else if len(peerRecs) == 0 {
			checks = append(checks, Check{Name: "Known peers", Status: StatusOK, Detail: "none registered"})
		} else {
			for _, p := range peerRecs {
				addr := net.JoinHostPort(p.WGIP, strconv.Itoa(p.Port))
				name := fmt.Sprintf("Peer %s %s", p.Name, addr)
				if err := probe(env, addr); err != nil {
					checks = append(checks, Check{
						Name: name, Status: StatusWarn, Detail: err.Error(),
						Fix: fmt.Sprintf("ensure %s is online with `wgmsg daemon` running (check `wg show`, then `wgmsg peer status %s`)", p.Name, p.Name),
					})
				} else {
					checks = append(checks, Check{Name: name, Status: StatusOK})
				}
			}
		}
	}

	return checks
}

func probe(env Env, addr string) error {
	conn, err := env.DialTimeout("tcp", addr, dialTimeout)
	if err != nil {
		return err
	}
	return conn.Close()
}

func containsIP(ips []string, want string) bool {
	wantIP := net.ParseIP(want)
	if wantIP == nil {
		return false
	}
	for _, raw := range ips {
		if ip := net.ParseIP(raw); ip != nil && ip.Equal(wantIP) {
			return true
		}
	}
	return false
}

// Format renders checks as aligned plain text with fix hints under failures.
func Format(checks []Check) string {
	width := 36
	for _, c := range checks {
		if len(c.Name)+2 > width {
			width = len(c.Name) + 2
		}
	}
	var b strings.Builder
	for _, c := range checks {
		line := fmt.Sprintf("%-*s%s", width, c.Name, c.Status)
		if c.Status != StatusOK && c.Detail != "" {
			line += "  " + c.Detail
		}
		b.WriteString(line + "\n")
		if c.Status != StatusOK && c.Fix != "" {
			fmt.Fprintf(&b, "%-*sfix: %s\n", width, "", c.Fix)
		}
	}
	return b.String()
}

// ExitCode returns 1 when any critical check failed, otherwise 0.
func ExitCode(checks []Check) int {
	for _, c := range checks {
		if c.Critical && c.Status == StatusFail {
			return 1
		}
	}
	return 0
}
