package transport

import (
	"net"
	"testing"
	"time"

	"github.com/awaleha/wg-messenger/internal/messages"
)

func TestSendToLocalListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	got := make(chan messages.Message, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		msg, err := messages.Decode(conn)
		if err != nil {
			return
		}
		got <- msg
	}()

	msg := messages.NewTextMessage("alice", "bob", "hello over tcp")
	if err := Send(ln.Addr().String(), msg, time.Second); err != nil {
		t.Fatalf("Send: %v", err)
	}

	select {
	case recv := <-got:
		if recv.ID != msg.ID || recv.Body != msg.Body || recv.From != "alice" || recv.To != "bob" {
			t.Fatalf("received %+v, want %+v", recv, msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the message")
	}
}

func TestSendUnreachablePeerReturnsError(t *testing.T) {
	// Reserve a port, then close it so the dial is refused.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()

	start := time.Now()
	err = Send(addr, messages.NewTextMessage("a", "b", "hi"), 200*time.Millisecond)
	if err == nil {
		t.Fatal("expected error dialing a closed port")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("Send took %v, want bounded by timeout", elapsed)
	}
}

func TestSendTimeoutOnBlackhole(t *testing.T) {
	// TEST-NET-1 is not routable; dial must fail or time out within the deadline.
	start := time.Now()
	err := Send("192.0.2.1:7777", messages.NewTextMessage("a", "b", "hi"), 150*time.Millisecond)
	if err == nil {
		t.Fatal("expected error dialing a blackhole address")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Send took %v, want bounded by timeout", elapsed)
	}
}

func TestProbe(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	if err := Probe(addr, time.Second); err != nil {
		t.Fatalf("Probe on open port: %v", err)
	}
	ln.Close()
	if err := Probe(addr, 200*time.Millisecond); err == nil {
		t.Fatal("expected error probing a closed port")
	}
}
