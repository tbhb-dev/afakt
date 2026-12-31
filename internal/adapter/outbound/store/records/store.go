// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package records implements the SQL common to both store dialects.
package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/projects"
)

// Store owns a migrated database.
type Store struct {
	projects.Store

	database       dialect.Database
	ReadWorkload   workloadReader
	workerConflict func(error) string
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

	pool := dialect.Database{DB: database, Postgres: driver == "pgx"}

	return Store{
		Store:          projects.New(pool),
		database:       pool,
		ReadWorkload:   workloadReader{pool},
		workerConflict: workerConflict,
	}, nil
}

// Close releases the database connection.
func (s Store) Close() error {
	err := s.database.DB.Close()
	if err != nil {
		return fmt.Errorf("close database: %w", err)
	}

	return nil
}

// Connected checks the live SQL pool.
func (s Store) Connected(ctx context.Context) bool { return s.database.DB.PingContext(ctx) == nil }
