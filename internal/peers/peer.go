package peers

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/awaleha/wg-messenger/internal/store"
)

// Peer is a known remote node.
type Peer struct {
	ID         string
	Name       string
	PublicKey  string
	WGIP       string
	Port       int
	CreatedAt  time.Time
	LastSeenAt *time.Time
}

// Addr is the peer's messenger daemon address (wg_ip:port).
func (p Peer) Addr() string {
	return net.JoinHostPort(p.WGIP, strconv.Itoa(p.Port))
}

// ValidateName rejects empty, overly long, or whitespace-containing names.
func ValidateName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("peer name is required")
	}
	if len(name) > 64 {
		return errors.New("peer name is too long (max 64)")
	}
	if strings.ContainsAny(name, " \t\r\n") {
		return errors.New("peer name must not contain whitespace")
	}
	return nil
}

// ValidateIP accepts any IPv4 or IPv6 address.
func ValidateIP(ip string) error {
	if net.ParseIP(strings.TrimSpace(ip)) == nil {
		return fmt.Errorf("invalid IP address %q", ip)
	}
	return nil
}

// ValidatePort accepts 1-65535.
func ValidatePort(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("port %d out of range (1-65535)", port)
	}
	return nil
}

// ValidatePublicKey accepts an empty key or a base64-encoded 32-byte WireGuard key.
func ValidatePublicKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		return fmt.Errorf("invalid public key encoding: %w", err)
	}
	if len(raw) != 32 {
		return fmt.Errorf("invalid public key length: expected 32 bytes, got %d", len(raw))
	}
	return nil
}

func fromRecord(r store.PeerRecord) Peer {
	return Peer{
		ID:         r.ID,
		Name:       r.Name,
		PublicKey:  r.PublicKey,
		WGIP:       r.WGIP,
		Port:       r.Port,
		CreatedAt:  r.CreatedAt,
		LastSeenAt: r.LastSeenAt,
	}
}
