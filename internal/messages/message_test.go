package messages

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestNewTextMessage(t *testing.T) {
	msg := NewTextMessage("alice", "bob", "hello")
	if msg.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if msg.From != "alice" || msg.To != "bob" || msg.Body != "hello" {
		t.Fatalf("unexpected fields: %+v", msg)
	}
	if msg.Type != MessageTypeChat {
		t.Fatalf("Type = %q, want %q", msg.Type, MessageTypeChat)
	}
	if msg.Timestamp.IsZero() || msg.Timestamp.Location() != time.UTC {
		t.Fatalf("Timestamp = %v, want non-zero UTC", msg.Timestamp)
	}
	if err := msg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	other := NewTextMessage("alice", "bob", "hello")
	if other.ID == msg.ID {
		t.Fatal("expected unique message IDs")
	}
}

func TestEncodeRejectsEmptyBody(t *testing.T) {
	msg := NewTextMessage("alice", "bob", "")
	var buf bytes.Buffer
	if err := Encode(&buf, msg); err == nil {
		t.Fatal("expected error for empty body")
	}
	if buf.Len() != 0 {
		t.Fatal("nothing should be written for an invalid message")
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	msg := NewTextMessage("alice", "bob", "hello json")
	var buf bytes.Buffer
	if err := Encode(&buf, msg); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !strings.HasSuffix(buf.String(), "\n") {
		t.Fatal("expected newline-delimited JSON")
	}
	got, err := Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got.ID != msg.ID || got.From != msg.From || got.To != msg.To || got.Type != msg.Type || got.Body != msg.Body {
		t.Fatalf("round trip mismatch: got %+v, want %+v", got, msg)
	}
	if !got.Timestamp.Equal(msg.Timestamp) {
		t.Fatalf("Timestamp = %v, want %v", got.Timestamp, msg.Timestamp)
	}
}

func TestDecodeInvalidJSON(t *testing.T) {
	_, err := Decode(strings.NewReader("not json\n"))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	if !strings.Contains(err.Error(), "decode message") {
		t.Fatalf("error = %q, want a useful decode message", err)
	}
}

func TestDecodeRejectsMissingFields(t *testing.T) {
	raw := `{"id":"1","from":"a","to":"b","type":"chat","body":"","sent_at":"2026-05-01T14:00:00Z"}` + "\n"
	_, err := Decode(strings.NewReader(raw))
	if err == nil {
		t.Fatal("expected error for empty body")
	}
}

func TestValidateTable(t *testing.T) {
	valid := NewTextMessage("alice", "bob", "hi")
	cases := map[string]func(*Message){
		"missing id":     func(m *Message) { m.ID = "" },
		"missing from":   func(m *Message) { m.From = " " },
		"missing to":     func(m *Message) { m.To = "" },
		"missing type":   func(m *Message) { m.Type = "" },
		"empty body":     func(m *Message) { m.Body = "   " },
		"zero timestamp": func(m *Message) { m.Timestamp = time.Time{} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			msg := valid
			mutate(&msg)
			if err := msg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
