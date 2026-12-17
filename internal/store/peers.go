package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// PeerRecord is one row in the peers table.
type PeerRecord struct {
	ID         string
	Name       string
	PublicKey  string
	WGIP       string
	Port       int
	CreatedAt  time.Time
	LastSeenAt *time.Time
}

// AddPeer inserts a peer; duplicate names return ErrPeerExists.
func (s *Store) AddPeer(p PeerRecord) error {
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.Exec(
		`INSERT INTO peers (id, name, public_key, wg_ip, port, created_at, last_seen_at)
		 VALUES (?, ?, ?, ?, ?, ?, NULL)`,
		p.ID, p.Name, p.PublicKey, p.WGIP, p.Port, formatTime(p.CreatedAt),
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return ErrPeerExists
		}
		return fmt.Errorf("insert peer: %w", err)
	}
	return nil
}

// GetPeer returns the peer with the given name, or ErrPeerNotFound.
func (s *Store) GetPeer(name string) (PeerRecord, error) {
	row := s.db.QueryRow(
		`SELECT id, name, COALESCE(public_key, ''), wg_ip, port, created_at, last_seen_at
		 FROM peers WHERE name = ?`, name)
	rec, err := scanPeer(row)
	if errors.Is(err, sql.ErrNoRows) {
		return PeerRecord{}, ErrPeerNotFound
	}
	return rec, err
}

// ListPeers returns all peers ordered by name.
func (s *Store) ListPeers() ([]PeerRecord, error) {
	rows, err := s.db.Query(
		`SELECT id, name, COALESCE(public_key, ''), wg_ip, port, created_at, last_seen_at
		 FROM peers ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list peers: %w", err)
	}
	defer rows.Close()
	var out []PeerRecord
	for rows.Next() {
		rec, err := scanPeer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// RemovePeer deletes a peer by name, or returns ErrPeerNotFound.
func (s *Store) RemovePeer(name string) error {
	res, err := s.db.Exec(`DELETE FROM peers WHERE name = ?`, name)
	if err != nil {
		return fmt.Errorf("remove peer: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrPeerNotFound
	}
	return nil
}

// TouchPeer updates last_seen_at when the named peer exists. Unknown peers are not an error.
func (s *Store) TouchPeer(name string, t time.Time) error {
	if t.IsZero() {
		t = time.Now().UTC()
	}
	_, err := s.db.Exec(`UPDATE peers SET last_seen_at = ? WHERE name = ?`, formatTime(t), name)
	if err != nil {
		return fmt.Errorf("touch peer: %w", err)
	}
	return nil
}

func scanPeer(row scanner) (PeerRecord, error) {
	var rec PeerRecord
	var created string
	var lastSeen sql.NullString
	if err := row.Scan(&rec.ID, &rec.Name, &rec.PublicKey, &rec.WGIP, &rec.Port, &created, &lastSeen); err != nil {
		return PeerRecord{}, err
	}
	t, err := parseTime(created)
	if err != nil {
		return PeerRecord{}, fmt.Errorf("peer %s created_at: %w", rec.Name, err)
	}
	rec.CreatedAt = t
	if lastSeen.Valid && lastSeen.String != "" {
		lt, err := parseTime(lastSeen.String)
		if err != nil {
			return PeerRecord{}, fmt.Errorf("peer %s last_seen_at: %w", rec.Name, err)
		}
		rec.LastSeenAt = &lt
	}
	return rec, nil
}
