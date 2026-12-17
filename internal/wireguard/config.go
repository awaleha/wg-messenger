package wireguard

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// PeerSpec is the data needed for one [Peer] block.
type PeerSpec struct {
	Name      string
	PublicKey string
	WGIP      string
}

// RenderInput is everything Render needs; same input always renders the same config.
type RenderInput struct {
	PrivateKey string
	Address    string
	ListenPort int
	Endpoint   string
	AllowedIPs string
	Keepalive  int
	Peers      []PeerSpec
}

func hostCIDR(ip string) (string, error) {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return "", fmt.Errorf("invalid IP address %q", ip)
	}
	if v4 := parsed.To4(); v4 != nil {
		return v4.String() + "/32", nil
	}
	return parsed.String() + "/128", nil
}

// Render builds a wg-quick-compatible config deterministically:
// peers are sorted by name (then IP), and peers without a public key are skipped.
func Render(in RenderInput) (string, error) {
	if _, err := DecodeKey(in.PrivateKey); err != nil {
		return "", fmt.Errorf("private key: %w", err)
	}
	addressCIDR, err := hostCIDR(in.Address)
	if err != nil {
		return "", err
	}
	if in.ListenPort == 0 {
		in.ListenPort = 51820
	}
	if in.Keepalive <= 0 {
		in.Keepalive = 25
	}
	if in.AllowedIPs != "" {
		if _, _, err := net.ParseCIDR(in.AllowedIPs); err != nil {
			return "", fmt.Errorf("allowed_ips: %w", err)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "[Interface]\nPrivateKey = %s\nAddress = %s\nListenPort = %d\n",
		strings.TrimSpace(in.PrivateKey), addressCIDR, in.ListenPort)

	peers := make([]PeerSpec, 0, len(in.Peers))
	for _, p := range in.Peers {
		if strings.TrimSpace(p.PublicKey) == "" {
			continue
		}
		peers = append(peers, p)
	}
	sort.SliceStable(peers, func(i, j int) bool {
		if peers[i].Name != peers[j].Name {
			return peers[i].Name < peers[j].Name
		}
		return peers[i].WGIP < peers[j].WGIP
	})

	for _, p := range peers {
		if _, err := DecodeKey(p.PublicKey); err != nil {
			return "", fmt.Errorf("peer %s public key: %w", p.Name, err)
		}
		allowed := in.AllowedIPs
		if allowed == "" {
			allowed, err = hostCIDR(p.WGIP)
			if err != nil {
				return "", fmt.Errorf("peer %s: %w", p.Name, err)
			}
		}
		endpoint := strings.TrimSpace(in.Endpoint)
		if endpoint == "" {
			endpoint = net.JoinHostPort(strings.TrimSpace(p.WGIP), strconv.Itoa(in.ListenPort))
		}
		fmt.Fprintf(&b, "\n[Peer]\n# %s\nPublicKey = %s\nAllowedIPs = %s\nEndpoint = %s\n",
			p.Name, strings.TrimSpace(p.PublicKey), allowed, endpoint)
		if in.Keepalive > 0 {
			fmt.Fprintf(&b, "PersistentKeepalive = %d\n", in.Keepalive)
		}
	}
	return b.String(), nil
}

// PeerBlock returns the safe [Peer] snippet for one node. It contains the public key only.
func PeerBlock(name, publicKey, wgIP string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", errors.New("peer name is required")
	}
	if _, err := DecodeKey(publicKey); err != nil {
		return "", fmt.Errorf("public key: %w", err)
	}
	cidr, err := hostCIDR(wgIP)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("[Peer]\n# %s\nPublicKey = %s\nAllowedIPs = %s\n", strings.TrimSpace(name), strings.TrimSpace(publicKey), cidr), nil
}

// WriteConfig writes content to path with 0600 permissions, creating the directory 0700.
func WriteConfig(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create WireGuard config directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return fmt.Errorf("write WireGuard config: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("set WireGuard config permissions: %w", err)
	}
	return nil
}
