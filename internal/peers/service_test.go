package peers

import (
	"encoding/base64"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awaleha/wg-messenger/internal/store"
)

func newService(t *testing.T) *Service {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "peers.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st)
}

func TestAddLookupListRemove(t *testing.T) {
	svc := newService(t)
	p, err := svc.Add("bob", "10.44.0.3", 7777, "")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if p.ID == "" || p.Name != "bob" || p.Addr() != "10.44.0.3:7777" {
		t.Fatalf("peer = %+v", p)
	}
	got, err := svc.Lookup("bob")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if got.WGIP != "10.44.0.3" || got.Port != 7777 {
		t.Fatalf("Lookup = %+v", got)
	}
	list, err := svc.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %v, %v", list, err)
	}
	if err := svc.Remove("bob"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := svc.Lookup("bob"); err == nil {
		t.Fatal("expected error looking up a removed peer")
	}
	if err := svc.Remove("bob"); err == nil {
		t.Fatal("expected error removing an unknown peer")
	}
}

func TestAddRejectsDuplicate(t *testing.T) {
	svc := newService(t)
	if _, err := svc.Add("bob", "10.44.0.3", 7777, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	_, err := svc.Add("bob", "10.44.0.4", 7777, "")
	if err == nil {
		t.Fatal("expected duplicate peer error")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("error = %q, want duplicate message", err)
	}
}

func TestAddValidation(t *testing.T) {
	shortKey := base64.StdEncoding.EncodeToString([]byte("short"))
	cases := map[string]struct {
		name, ip string
		port     int
		key      string
	}{
		"empty name":    {"", "10.44.0.3", 7777, ""},
		"space in name": {"bad name", "10.44.0.3", 7777, ""},
		"bad ip":        {"bob", "not-an-ip", 7777, ""},
		"zero port":     {"bob", "10.44.0.3", 0, ""},
		"large port":    {"bob", "10.44.0.3", 70000, ""},
		"bad key":       {"bob", "10.44.0.3", 7777, "not base64!!"},
		"short key":     {"bob", "10.44.0.3", 7777, shortKey},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc := newService(t)
			if _, err := svc.Add(tc.name, tc.ip, tc.port, tc.key); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestAddAcceptsValidPublicKey(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	svc := newService(t)
	p, err := svc.Add("bob", "10.44.0.3", 7777, key)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if p.PublicKey != key {
		t.Fatalf("PublicKey = %q, want %q", p.PublicKey, key)
	}
}
