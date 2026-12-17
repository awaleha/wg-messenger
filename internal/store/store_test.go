package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestMigrationsRunAndAreIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	st, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	v, err := st.SchemaVersion()
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if v != len(migrations) {
		t.Fatalf("schema version = %d, want %d", v, len(migrations))
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// Reopening runs Migrate again; it must be a no-op and keep data usable.
	st2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer st2.Close()
	v2, err := st2.SchemaVersion()
	if err != nil || v2 != v {
		t.Fatalf("schema version after reopen = %d (err %v), want %d", v2, err, v)
	}
	if err := st2.AddPeer(PeerRecord{ID: "p1", Name: "bob", WGIP: "10.44.0.3", Port: 7777}); err != nil {
		t.Fatalf("peers table missing after reopen: %v", err)
	}
}

func TestSaveMessageAndDuplicateIgnored(t *testing.T) {
	st := openTest(t)
	rec := MessageRecord{
		ID:        "m1",
		PeerID:    "bob",
		Direction: DirectionInbound,
		Body:      "hello",
		Status:    StatusReceived,
		CreatedAt: time.Now().UTC(),
	}
	inserted, err := st.SaveMessage(rec)
	if err != nil || !inserted {
		t.Fatalf("first SaveMessage = %v, %v; want true, nil", inserted, err)
	}
	dup, err := st.SaveMessage(rec)
	if err != nil {
		t.Fatalf("duplicate SaveMessage: %v", err)
	}
	if dup {
		t.Fatal("duplicate message should be ignored")
	}
	n, err := st.CountMessages()
	if err != nil || n != 1 {
		t.Fatalf("CountMessages = %d, %v; want 1", n, err)
	}
	got, err := st.GetMessage("m1")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if got.Body != "hello" || got.PeerID != "bob" || got.Direction != DirectionInbound {
		t.Fatalf("stored record = %+v", got)
	}
}

func TestInboxAndChat(t *testing.T) {
	st := openTest(t)
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	save := func(id, peer, dir, body string, offset time.Duration) {
		t.Helper()
		if _, err := st.SaveMessage(MessageRecord{
			ID: id, PeerID: peer, Direction: dir, Body: body, Status: StatusReceived, CreatedAt: base.Add(offset),
		}); err != nil {
			t.Fatalf("SaveMessage(%s): %v", id, err)
		}
	}
	save("m1", "bob", DirectionInbound, "first", 0)
	save("m2", "bob", DirectionOutbound, "second", time.Second)
	save("m3", "carol", DirectionInbound, "third", 2*time.Second)

	inbox, err := st.Inbox(10)
	if err != nil {
		t.Fatalf("Inbox: %v", err)
	}
	if len(inbox) != 2 {
		t.Fatalf("inbox len = %d, want 2 (inbound only)", len(inbox))
	}
	if inbox[0].ID != "m3" || inbox[1].ID != "m1" {
		t.Fatalf("inbox order = %s, %s; want m3, m1 (newest first)", inbox[0].ID, inbox[1].ID)
	}

	chat, err := st.Chat("bob", 10)
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if len(chat) != 2 || chat[0].ID != "m1" || chat[1].ID != "m2" {
		t.Fatalf("chat bob = %+v, want m1 then m2", chat)
	}

	limited, err := st.Chat("bob", 1)
	if err != nil {
		t.Fatalf("Chat limit: %v", err)
	}
	if len(limited) != 1 || limited[0].ID != "m2" {
		t.Fatalf("limited chat = %+v, want most recent m2", limited)
	}

	none, err := st.Chat("nobody", 10)
	if err != nil {
		t.Fatalf("Chat unknown: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("chat unknown len = %d, want 0", len(none))
	}
}

func TestUpdateMessageStatus(t *testing.T) {
	st := openTest(t)
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	if _, err := st.SaveMessage(MessageRecord{
		ID: "m1", PeerID: "bob", Direction: DirectionOutbound, Body: "hi", Status: StatusQueued, CreatedAt: base,
	}); err != nil {
		t.Fatalf("SaveMessage: %v", err)
	}
	delivered := base.Add(time.Minute)
	if err := st.UpdateMessageStatus("m1", StatusDelivered, &delivered); err != nil {
		t.Fatalf("UpdateMessageStatus: %v", err)
	}
	got, err := st.GetMessage("m1")
	if err != nil {
		t.Fatalf("GetMessage: %v", err)
	}
	if got.Status != StatusDelivered {
		t.Fatalf("status = %q, want %q", got.Status, StatusDelivered)
	}
	if got.DeliveredAt == nil || !got.DeliveredAt.Equal(delivered) {
		t.Fatalf("delivered_at = %v, want %v", got.DeliveredAt, delivered)
	}
	if err := st.UpdateMessageStatus("missing", StatusFailed, nil); err == nil {
		t.Fatal("expected error for unknown message id")
	}
}

func TestPeerCRUD(t *testing.T) {
	st := openTest(t)
	created := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	p := PeerRecord{ID: "p1", Name: "bob", PublicKey: "key", WGIP: "10.44.0.3", Port: 7777, CreatedAt: created}
	if err := st.AddPeer(p); err != nil {
		t.Fatalf("AddPeer: %v", err)
	}
	if err := st.AddPeer(PeerRecord{ID: "p2", Name: "bob", WGIP: "10.44.0.4", Port: 7777}); !errors.Is(err, ErrPeerExists) {
		t.Fatalf("duplicate AddPeer error = %v, want ErrPeerExists", err)
	}

	got, err := st.GetPeer("bob")
	if err != nil {
		t.Fatalf("GetPeer: %v", err)
	}
	if got.WGIP != "10.44.0.3" || got.PublicKey != "key" || got.Port != 7777 {
		t.Fatalf("GetPeer = %+v", got)
	}

	list, err := st.ListPeers()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListPeers = %v, %v; want 1 peer", list, err)
	}

	seen := created.Add(time.Hour)
	if err := st.TouchPeer("bob", seen); err != nil {
		t.Fatalf("TouchPeer: %v", err)
	}
	got, _ = st.GetPeer("bob")
	if got.LastSeenAt == nil || !got.LastSeenAt.Equal(seen) {
		t.Fatalf("LastSeenAt = %v, want %v", got.LastSeenAt, seen)
	}
	if err := st.TouchPeer("nobody", seen); err != nil {
		t.Fatalf("TouchPeer unknown should be a no-op, got %v", err)
	}

	if err := st.RemovePeer("bob"); err != nil {
		t.Fatalf("RemovePeer: %v", err)
	}
	if _, err := st.GetPeer("bob"); !errors.Is(err, ErrPeerNotFound) {
		t.Fatalf("GetPeer after remove = %v, want ErrPeerNotFound", err)
	}
	if err := st.RemovePeer("bob"); !errors.Is(err, ErrPeerNotFound) {
		t.Fatalf("second RemovePeer = %v, want ErrPeerNotFound", err)
	}
}
