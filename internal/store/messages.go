package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const (
	DirectionInbound  = "inbound"
	DirectionOutbound = "outbound"

	StatusQueued    = "queued"
	StatusSent      = "sent"
	StatusDelivered = "delivered"
	StatusFailed    = "failed"
	StatusReceived  = "received"
)

// MessageRecord is one stored message. PeerID is the other party's name:
// the sender for inbound rows and the recipient for outbound rows.
type MessageRecord struct {
	ID          string
	PeerID      string
	Direction   string
	Body        string
	Status      string
	CreatedAt   time.Time
	DeliveredAt *time.Time
}

// SaveMessage inserts rec, ignoring duplicates by message ID.
// It reports whether a new row was inserted.
func (s *Store) SaveMessage(rec MessageRecord) (bool, error) {
	if rec.ID == "" {
		return false, errors.New("message id is required")
	}
	if rec.Direction != DirectionInbound && rec.Direction != DirectionOutbound {
		return false, fmt.Errorf("invalid direction %q", rec.Direction)
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now().UTC()
	}
	var delivered any
	if rec.DeliveredAt != nil {
		delivered = formatTime(*rec.DeliveredAt)
	}
	res, err := s.db.Exec(
		`INSERT INTO messages (id, peer_id, direction, body, status, created_at, delivered_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO NOTHING`,
		rec.ID, rec.PeerID, rec.Direction, rec.Body, rec.Status, formatTime(rec.CreatedAt), delivered,
	)
	if err != nil {
		return false, fmt.Errorf("insert message: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// UpdateMessageStatus changes a message's status and sets delivered_at when provided.
func (s *Store) UpdateMessageStatus(id, status string, deliveredAt *time.Time) error {
	var delivered any
	if deliveredAt != nil {
		delivered = formatTime(*deliveredAt)
	}
	res, err := s.db.Exec(
		`UPDATE messages SET status = ?, delivered_at = COALESCE(?, delivered_at) WHERE id = ?`,
		status, delivered, id,
	)
	if err != nil {
		return fmt.Errorf("update message status: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("message %s not found", id)
	}
	return nil
}

// GetMessage returns one message by ID.
func (s *Store) GetMessage(id string) (MessageRecord, error) {
	row := s.db.QueryRow(
		`SELECT id, COALESCE(peer_id, ''), direction, body, status, created_at, delivered_at
		 FROM messages WHERE id = ?`, id)
	rec, err := scanMessage(row)
	if errors.Is(err, sql.ErrNoRows) {
		return MessageRecord{}, fmt.Errorf("message %s not found", id)
	}
	return rec, err
}

// CountMessages returns the number of stored messages.
func (s *Store) CountMessages() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&n)
	return n, err
}

// Inbox returns recent inbound messages, newest first. limit <= 0 means 20.
func (s *Store) Inbox(limit int) ([]MessageRecord, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(
		`SELECT id, COALESCE(peer_id, ''), direction, body, status, created_at, delivered_at
		 FROM messages WHERE direction = ?
		 ORDER BY created_at DESC, id DESC LIMIT ?`, DirectionInbound, limit)
	if err != nil {
		return nil, fmt.Errorf("query inbox: %w", err)
	}
	defer rows.Close()
	return scanMessages(rows)
}

// Chat returns messages involving peer in both directions, oldest first.
// limit <= 0 means 50.
func (s *Store) Chat(peer string, limit int) ([]MessageRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, peer_id, direction, body, status, created_at, delivered_at FROM (
			SELECT id, COALESCE(peer_id, '') AS peer_id, direction, body, status, created_at, delivered_at
			FROM messages WHERE peer_id = ?
			ORDER BY created_at DESC, id DESC LIMIT ?
		) ORDER BY created_at ASC, id ASC`, peer, limit)
	if err != nil {
		return nil, fmt.Errorf("query chat: %w", err)
	}
	defer rows.Close()
	return scanMessages(rows)
}

func scanMessage(row scanner) (MessageRecord, error) {
	var rec MessageRecord
	var created string
	var delivered sql.NullString
	if err := row.Scan(&rec.ID, &rec.PeerID, &rec.Direction, &rec.Body, &rec.Status, &created, &delivered); err != nil {
		return MessageRecord{}, err
	}
	t, err := parseTime(created)
	if err != nil {
		return MessageRecord{}, fmt.Errorf("message %s created_at: %w", rec.ID, err)
	}
	rec.CreatedAt = t
	if delivered.Valid && delivered.String != "" {
		dt, err := parseTime(delivered.String)
		if err != nil {
			return MessageRecord{}, fmt.Errorf("message %s delivered_at: %w", rec.ID, err)
		}
		rec.DeliveredAt = &dt
	}
	return rec, nil
}

func scanMessages(rows *sql.Rows) ([]MessageRecord, error) {
	var out []MessageRecord
	for rows.Next() {
		rec, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}
