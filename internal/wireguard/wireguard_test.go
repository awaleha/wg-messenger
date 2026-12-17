package wireguard

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testPrivateKey(t *testing.T) []byte {
	t.Helper()
	key, err := GeneratePrivateKey()
	if err != nil {
		t.Fatalf("GeneratePrivateKey: %v", err)
	}
	return key
}

func testPublicKey(t *testing.T) string {
	t.Helper()
	pub, err := PublicKey(testPrivateKey(t))
	if err != nil {
		t.Fatalf("PublicKey: %v", err)
	}
	return EncodeKey(pub)
}

func TestGenerateKeyPair(t *testing.T) {
	priv, err := GeneratePrivateKey()
	if err != nil {
		t.Fatalf("GeneratePrivateKey: %v", err)
	}
	if len(priv) != KeySize {
		t.Fatalf("private key length = %d, want %d", len(priv), KeySize)
	}
	if priv[0]&7 != 0 || priv[31]&128 != 0 || priv[31]&64 == 0 {
		t.Fatalf("private key is not clamped: %x", priv)
	}
	pub, err := PublicKey(priv)
	if err != nil {
		t.Fatalf("PublicKey: %v", err)
	}
	if len(pub) != KeySize {
		t.Fatalf("public key length = %d, want %d", len(pub), KeySize)
	}
	encoded := EncodeKey(pub)
	decoded, err := DecodeKey(encoded)
	if err != nil || len(decoded) != KeySize {
		t.Fatalf("DecodeKey round trip = %x, %v", decoded, err)
	}
	if _, err := DecodeKey("not-a-key"); err == nil {
		t.Fatal("expected error decoding garbage")
	}
}

// RFC 7748 Section 6.1 X25519 test vector: private key -> public key.
func TestPublicKeyRFC7748Vector(t *testing.T) {
	priv, err := hex.DecodeString("77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a")
	if err != nil {
		t.Fatalf("decode vector: %v", err)
	}
	pub, err := PublicKey(priv)
	if err != nil {
		t.Fatalf("PublicKey: %v", err)
	}
	const want = "8520f0098930a754748b7ddcb43ef75a0dbf3a0d26381af4eba4a98eaa9b4e6a"
	if got := hex.EncodeToString(pub); got != want {
		t.Fatalf("public key = %s, want %s", got, want)
	}
}

func TestPublicKeyDeterministic(t *testing.T) {
	priv := testPrivateKey(t)
	a, err := PublicKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	b, err := PublicKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatal("PublicKey is not deterministic")
	}
	if _, err := PublicKey([]byte("short")); err == nil {
		t.Fatal("expected error for short private key")
	}
}

func TestRenderIsDeterministic(t *testing.T) {
	priv := EncodeKey(testPrivateKey(t))
	pubBob := testPublicKey(t)
	pubCarol := testPublicKey(t)

	in := RenderInput{
		PrivateKey: priv,
		Address:    "10.44.0.2",
		ListenPort: 51820,
		Keepalive:  25,
		Peers: []PeerSpec{
			{Name: "carol", PublicKey: pubCarol, WGIP: "10.44.0.4"},
			{Name: "bob", PublicKey: pubBob, WGIP: "10.44.0.3"},
		},
	}
	first, err := Render(in)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	second, err := Render(in)
	if err != nil {
		t.Fatalf("Render second: %v", err)
	}
	if first != second {
		t.Fatal("Render is not deterministic")
	}
	if strings.Index(first, "# bob") > strings.Index(first, "# carol") {
		t.Fatal("peers are not sorted by name")
	}
	for _, want := range []string{
		"[Interface]",
		"PrivateKey = " + priv,
		"Address = 10.44.0.2/32",
		"ListenPort = 51820",
		"# bob",
		"PublicKey = " + pubBob,
		"AllowedIPs = 10.44.0.3/32",
		"Endpoint = 10.44.0.3:51820",
		"PersistentKeepalive = 25",
	} {
		if !strings.Contains(first, want) {
			t.Fatalf("config missing %q:\n%s", want, first)
		}
	}
	if strings.Count(first, priv) != 1 {
		t.Fatal("private key should appear exactly once")
	}
}

func TestRenderOverridesAndSkip(t *testing.T) {
	priv := EncodeKey(testPrivateKey(t))
	pub := testPublicKey(t)
	out, err := Render(RenderInput{
		PrivateKey: priv,
		Address:    "10.44.0.2",
		Endpoint:   "192.168.44.3:51820",
		AllowedIPs: "10.44.0.0/24",
		Peers: []PeerSpec{
			{Name: "bob", PublicKey: pub, WGIP: "10.44.0.3"},
			{Name: "nokey", PublicKey: "", WGIP: "10.44.0.5"},
		},
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(out, "Endpoint = 192.168.44.3:51820") {
		t.Fatalf("endpoint override missing:\n%s", out)
	}
	if !strings.Contains(out, "AllowedIPs = 10.44.0.0/24") {
		t.Fatalf("allowed_ips override missing:\n%s", out)
	}
	if strings.Contains(out, "nokey") {
		t.Fatalf("peer without public key should be skipped:\n%s", out)
	}
}

func TestRenderRejectsBadInput(t *testing.T) {
	priv := EncodeKey(testPrivateKey(t))
	pub := testPublicKey(t)
	cases := map[string]RenderInput{
		"empty private key": {PrivateKey: "", Address: "10.44.0.2"},
		"bad private key":   {PrivateKey: "garbage", Address: "10.44.0.2"},
		"bad address":       {PrivateKey: priv, Address: "nope"},
		"bad peer key":      {PrivateKey: priv, Address: "10.44.0.2", Peers: []PeerSpec{{Name: "bob", PublicKey: "bad", WGIP: "10.44.0.3"}}},
		"bad peer ip":       {PrivateKey: priv, Address: "10.44.0.2", Peers: []PeerSpec{{Name: "bob", PublicKey: pub, WGIP: "bad"}}},
		"bad allowed ips":   {PrivateKey: priv, Address: "10.44.0.2", AllowedIPs: "nope"},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Render(in); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestPeerBlockNeverContainsPrivateKey(t *testing.T) {
	priv := testPrivateKey(t)
	pub, err := PublicKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	block, err := PeerBlock("alice", EncodeKey(pub), "10.44.0.2")
	if err != nil {
		t.Fatalf("PeerBlock: %v", err)
	}
	for _, want := range []string{"[Peer]", "# alice", "PublicKey = " + EncodeKey(pub), "AllowedIPs = 10.44.0.2/32"} {
		if !strings.Contains(block, want) {
			t.Fatalf("block missing %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, EncodeKey(priv)) {
		t.Fatal("peer block leaked the private key")
	}
	if _, err := PeerBlock("alice", "bad-key", "10.44.0.2"); err == nil {
		t.Fatal("expected error for invalid public key")
	}
	if _, err := PeerBlock("alice", EncodeKey(pub), "bad-ip"); err == nil {
		t.Fatal("expected error for invalid IP")
	}
}

func TestKeyAndConfigFilePermissions(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "keys", "private.key")
	priv := testPrivateKey(t)
	if err := WritePrivateKey(keyPath, priv); err != nil {
		t.Fatalf("WritePrivateKey: %v", err)
	}
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("stat key: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("key perm = %o, want 0600", perm)
	}
	read, err := ReadPrivateKey(keyPath)
	if err != nil || string(read) != string(priv) {
		t.Fatalf("ReadPrivateKey = %x, %v", read, err)
	}

	cfgPath := filepath.Join(dir, "wg", "wg-msg0.conf")
	if err := WriteConfig(cfgPath, "[Interface]\n"); err != nil {
		t.Fatalf("WriteConfig: %v", err)
	}
	info, err = os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("stat config: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("config perm = %o, want 0600", perm)
	}

	if _, err := ReadPrivateKey(filepath.Join(dir, "missing.key")); err == nil {
		t.Fatal("expected error for missing key file")
	}
}
