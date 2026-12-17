package daemon

import (
	"context"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/awaleha/wg-messenger/internal/messages"
	"github.com/awaleha/wg-messenger/internal/store"
	"github.com/awaleha/wg-messenger/internal/transport"
)

func TestValidateListenAddr(t *testing.T) {
	ok := []string{"10.44.0.2:7777", "127.0.0.1:7777", "[::1]:7777"}
	for _, addr := range ok {
		if err := ValidateListenAddr(addr); err != nil {
			t.Errorf("ValidateListenAddr(%q) = %v, want nil", addr, err)
		}
	}
	bad := []string{"0.0.0.0:7777", ":7777", "[::]:7777", "not-an-addr", "10.44.0.2:99999", "10.44.0.2:notaport"}
	for _, addr := range bad {
		if err := ValidateListenAddr(addr); err == nil {
			t.Errorf("ValidateListenAddr(%q) = nil, want error", addr)
		}
	}
}

func startTestDaemon(t *testing.T) (*store.Store, context.CancelFunc, <-chan error, string) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "daemon.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { st.Close() })

	d, err := New("", st)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- ServeListener(ctx, d, ln) }()
	t.Cleanup(cancel)
	return st, cancel, done, ln.Addr().String()
}

func sendWithRetry(t *testing.T, addr string, msg messages.Message) {
	t.Helper()
	var err error
	for i := 0; i < 100; i++ {
		if err = transport.Send(addr, msg, time.Second); err == nil {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("send to %s failed: %v", addr, err)
}

func waitForMessage(t *testing.T, st *store.Store, id string) store.MessageRecord {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		rec, err := st.GetMessage(id)
		if err == nil {
			return rec
		}
		if time.Now().After(deadline) {
			t.Fatalf("message %s not stored: %v", id, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestServeStoresInboundMessage(t *testing.T) {
	st, cancel, done, addr := startTestDaemon(t)
	msg := messages.NewTextMessage("alice", "bob", "hello daemon")
	sendWithRetry(t, addr, msg)

	rec := waitForMessage(t, st, msg.ID)
	if rec.Direction != store.DirectionInbound || rec.PeerID != "alice" || rec.Status != store.StatusReceived || rec.Body != "hello daemon" {
		t.Fatalf("stored record = %+v", rec)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ServeListener: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("daemon did not shut down")
	}
}

func TestMalformedConnectionDoesNotStopListener(t *testing.T) {
	st, cancel, done, addr := startTestDaemon(t)
	defer func() {
		cancel()
		<-done
	}()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if _, err := conn.Write([]byte("not json at all\n")); err != nil {
		t.Fatalf("write garbage: %v", err)
	}
	conn.Close()

	// The listener must still accept and store a valid message.
	msg := messages.NewTextMessage("alice", "bob", "still alive")
	sendWithRetry(t, addr, msg)
	rec := waitForMessage(t, st, msg.ID)
	if rec.Body != "still alive" {
		t.Fatalf("stored body = %q", rec.Body)
	}
}
