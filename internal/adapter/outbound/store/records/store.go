// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package records implements the SQL common to both store dialects.
package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Store owns a migrated database.
type Store struct {
	db       *sql.DB
	tx       *sql.Tx
	postgres bool
}

// Open applies the embedded, idempotent migrations in order.
func Open(ctx context.Context, driver, path string, migrations ...string) (Store, error) {
	database, err := sql.Open(driver, path)
	if err != nil {
		return Store{}, fmt.Errorf("open database: %w", err)
	}

	if driver == "sqlite" {
		// Each connection to :memory: owns a separate database.
		database.SetMaxOpenConns(1)
	}

	for _, migration := range migrations {
		_, err = database.ExecContext(ctx, migration)
		if err != nil {
			return Store{}, fmt.Errorf("migrate database: %w", errors.Join(err, database.Close()))
		}
	}

	return Store{db: database, tx: nil, postgres: driver == "pgx"}, nil
}

// Close releases the database connection.
func (s Store) Close() error {
	err := s.db.Close()
	if err != nil {
		return fmt.Errorf("close database: %w", err)
	}

	return nil
}

// WriteEvent inserts an event at seq.
func (s Store) WriteEvent(ctx context.Context, seq int64, body string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO events (seq, body) VALUES ($1, $2)", seq, body)
	if err != nil {
		return fmt.Errorf("insert event: %w", err)
	}

	return nil
}

// ReadEvent returns the event body at seq.
func (s Store) ReadEvent(ctx context.Context, seq int64) (string, error) {
	var body string

	err := s.db.QueryRowContext(ctx, "SELECT body FROM events WHERE seq = $1", seq).Scan(&body)
	if err != nil {
		return "", fmt.Errorf("read event: %w", err)
	}

	return body, nil
}

// Connected checks the live SQL pool.
func (s Store) Connected(ctx context.Context) bool { return s.db.PingContext(ctx) == nil }
