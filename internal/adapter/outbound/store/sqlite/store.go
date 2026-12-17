// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	_ "modernc.org/sqlite" // Register the SQLite driver with database/sql.
)

// Store persists events in SQLite.
type Store struct{ db *sql.DB }

// Open opens the database and applies the initial migration.
func Open(ctx context.Context, path string) (Store, error) {
	database, err := sql.Open("sqlite", path)
	if err != nil {
		return Store{}, fmt.Errorf("open SQLite: %w", err)
	}

	// Each connection to :memory: owns a separate database.
	database.SetMaxOpenConns(1)

	_, err = database.ExecContext(ctx, createEvents)
	if err != nil {
		return Store{}, fmt.Errorf("create events: %w", errors.Join(err, database.Close()))
	}

	return Store{db: database}, nil
}

// Close releases the database connection.
func (s Store) Close() error {
	err := s.db.Close()
	if err != nil {
		return fmt.Errorf("close SQLite: %w", err)
	}

	return nil
}

// WriteEvent inserts an event at seq.
func (s Store) WriteEvent(ctx context.Context, seq int64, body string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO events (seq, body) VALUES (?, ?)", seq, body)
	if err != nil {
		return fmt.Errorf("insert event: %w", err)
	}

	return nil
}

// ReadEvent returns the event body at seq.
func (s Store) ReadEvent(ctx context.Context, seq int64) (string, error) {
	var body string

	err := s.db.QueryRowContext(ctx, "SELECT body FROM events WHERE seq = ?", seq).Scan(&body)
	if err != nil {
		return "", fmt.Errorf("read event: %w", err)
	}

	return body, nil
}
