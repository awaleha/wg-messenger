package messages

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
)

const MessageTypeChat = "chat"

// Message is the JSON envelope sent between peers.
type Message struct {
	ID        string    `json:"id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Type      string    `json:"type"`
	Body      string    `json:"body"`
	Timestamp time.Time `json:"sent_at"`
}

// NewTextMessage builds a chat message with a fresh UUID and UTC timestamp.
func NewTextMessage(from, to, body string) Message {
	return Message{
		ID:        uuid.New().String(),
		From:      from,
		To:        to,
		Type:      MessageTypeChat,
		Body:      body,
		Timestamp: time.Now().UTC(),
	}
}

// Validate rejects messages that are missing required fields or carry an empty body.
func (m Message) Validate() error {
	switch {
	case strings.TrimSpace(m.ID) == "":
		return errors.New("message id is required")
	case strings.TrimSpace(m.From) == "":
		return errors.New("message from is required")
	case strings.TrimSpace(m.To) == "":
		return errors.New("message to is required")
	case strings.TrimSpace(m.Type) == "":
		return errors.New("message type is required")
	case strings.TrimSpace(m.Body) == "":
		return errors.New("message body cannot be empty")
	case m.Timestamp.IsZero():
		return errors.New("message sent_at is required")
	}
	return nil
}

// Encode validates msg and writes it as one newline-delimited JSON object.
func Encode(w io.Writer, msg Message) error {
	if err := msg.Validate(); err != nil {
		return fmt.Errorf("encode message: %w", err)
	}
	if err := json.NewEncoder(w).Encode(msg); err != nil {
		return fmt.Errorf("encode message: %w", err)
	}
	return nil
}

// Decode reads one newline-delimited JSON object and validates it.
func Decode(r io.Reader) (Message, error) {
	var msg Message
	if err := json.NewDecoder(r).Decode(&msg); err != nil {
		return Message{}, fmt.Errorf("decode message: %w", err)
	}
	if err := msg.Validate(); err != nil {
		return Message{}, fmt.Errorf("decode message: %w", err)
	}
	return msg, nil
}
