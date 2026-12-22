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

// ErrOutdated refuses a database that holds tables but no migration record.
var ErrOutdated = errors.New(
	"the database was created before afakt recorded migrations: delete it and start again",
)

// Open opens the database and runs migrate on it.
func Open(ctx context.Context, driver, path string, migrate func(*sql.DB) error) (Store, error) {
	database, err := sql.Open(driver, path)
	if err != nil {
		return Store{}, fmt.Errorf("open database: %w", err)
	}

	if driver == "sqlite" {
		// Each connection to :memory: owns a separate database.
		database.SetMaxOpenConns(1)
	}

	err = errors.Join(database.PingContext(ctx))
	if err == nil {
		err = migrate(database)
	}

	if err != nil {
		return Store{}, errors.Join(err, database.Close())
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

// Connected checks the live SQL pool.
func (s Store) Connected(ctx context.Context) bool { return s.db.PingContext(ctx) == nil }
