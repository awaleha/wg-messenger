package store

import "fmt"

type migration struct {
	version    int
	name       string
	statements []string
}

var migrations = []migration{
	{
		version: 1,
		name:    "create messages table",
		statements: []string{
			`CREATE TABLE IF NOT EXISTS messages (
				id TEXT PRIMARY KEY,
				peer_id TEXT,
				direction TEXT NOT NULL,
				body TEXT NOT NULL,
				status TEXT NOT NULL,
				created_at DATETIME NOT NULL,
				delivered_at DATETIME
			)`,
			`CREATE INDEX IF NOT EXISTS idx_messages_direction_created ON messages(direction, created_at)`,
			`CREATE INDEX IF NOT EXISTS idx_messages_peer_created ON messages(peer_id, created_at)`,
		},
	},
	{
		version: 2,
		name:    "create peers table",
		statements: []string{
			`CREATE TABLE IF NOT EXISTS peers (
				id TEXT PRIMARY KEY,
				name TEXT NOT NULL UNIQUE,
				public_key TEXT,
				wg_ip TEXT NOT NULL,
				port INTEGER NOT NULL DEFAULT 7777,
				created_at DATETIME NOT NULL,
				last_seen_at DATETIME
			)`,
		},
	},
}

// Migrate applies migrations newer than PRAGMA user_version inside transactions.
func (s *Store) Migrate() error {
	var current int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	for _, m := range migrations {
		if m.version <= current {
			continue
		}
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %d (%s): %w", m.version, m.name, err)
		}
		for _, stmt := range m.statements {
			if _, err := tx.Exec(stmt); err != nil {
				tx.Rollback()
				return fmt.Errorf("migration %d (%s): %w", m.version, m.name, err)
			}
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, m.version)); err != nil {
			tx.Rollback()
			return fmt.Errorf("set schema version %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d (%s): %w", m.version, m.name, err)
		}
	}
	return nil
}

// SchemaVersion returns PRAGMA user_version.
func (s *Store) SchemaVersion() (int, error) {
	var v int
	err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v)
	return v, err
}
