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
	connection

	ReadWorkload   workloadReader
	workerConflict func(error) string
}

type connection struct {
	db       *sql.DB
	postgres bool
}

// Open opens the database and runs migrate on it.
func Open(
	ctx context.Context,
	driver, path string,
	workerConflict func(error) string,
	migrate func(*sql.DB) error,
) (Store, error) {
	database, err := sql.Open(driver, path)
	if err != nil {
		return Store{}, fmt.Errorf("open database: %w", err)
	}

	if driver == "sqlite" {
		// SQLite allows only one writer at a time.
		database.SetMaxOpenConns(1)
	}

	err = errors.Join(database.PingContext(ctx))
	if err == nil {
		err = migrate(database)
	}

	if err != nil {
		return Store{}, errors.Join(err, database.Close())
	}

	conn := connection{db: database, postgres: driver == "pgx"}

	return Store{
		connection:     conn,
		ReadWorkload:   workloadReader{conn},
		workerConflict: workerConflict,
	}, nil
}

// ErrStopped says that the caller asked to stop while the database opened. That's no
// failure of the database.
var ErrStopped = errors.New("stopped while the database opened")

// Connect opens the database with open, which also returns the path of its file, or "" if
// it has none. If ctx ends while open fails, the error wraps [ErrStopped].
func Connect(
	ctx context.Context, open func(context.Context) (Store, string, error),
) (Store, string, error) {
	store, path, err := open(ctx)
	if err != nil && ctx.Err() != nil {
		return Store{}, "", fmt.Errorf("%w: %w", ErrStopped, err)
	}

	return store, path, err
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
