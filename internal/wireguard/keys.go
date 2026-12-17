package wireguard

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// KeySize is the length in bytes of a WireGuard Curve25519 key.
const KeySize = 32

// GeneratePrivateKey returns 32 random bytes clamped the way WireGuard expects.
func GeneratePrivateKey() ([]byte, error) {
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generate private key: %w", err)
	}
	key[0] &= 248
	key[31] &= 127
	key[31] |= 64
	return key, nil
}

// PublicKey derives the Curve25519 public key for a private key.
// This is key derivation only; no WireGuard encryption is implemented here.
func PublicKey(private []byte) ([]byte, error) {
	if len(private) != KeySize {
		return nil, fmt.Errorf("invalid private key length %d (want %d)", len(private), KeySize)
	}
	key, err := ecdh.X25519().NewPrivateKey(private)
	if err != nil {
		return nil, fmt.Errorf("private key: %w", err)
	}
	return key.PublicKey().Bytes(), nil
}

// EncodeKey returns the standard base64 form WireGuard tools use.
func EncodeKey(key []byte) string {
	return base64.StdEncoding.EncodeToString(key)
}

// DecodeKey parses a base64 WireGuard key and checks its length.
func DecodeKey(encoded string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, fmt.Errorf("invalid key encoding: %w", err)
	}
	if len(raw) != KeySize {
		return nil, fmt.Errorf("invalid key length %d (want %d)", len(raw), KeySize)
	}
	return raw, nil
}

// WritePrivateKey writes the base64 key to path with 0600 permissions.
func WritePrivateKey(path string, key []byte) error {
	if len(key) != KeySize {
		return fmt.Errorf("invalid private key length %d (want %d)", len(key), KeySize)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create key directory: %w", err)
	}
	content := EncodeKey(key) + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return fmt.Errorf("write private key: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("set private key permissions: %w", err)
	}
	return nil
}

// ReadPrivateKey reads and decodes a private key file.
func ReadPrivateKey(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no private key at %s; run `wgmsg wg keygen` first", path)
		}
		return nil, fmt.Errorf("read private key: %w", err)
	}
	return DecodeKey(string(data))
}
