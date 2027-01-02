// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package database is the server's one pool of connections, to SQLite or to
// PostgreSQL. The packages sqlite and postgres open it, and each module gets a
// [Handle] of its own. No database driver is imported here.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Driver is what differs between the two databases. The packages sqlite and
// postgres hand it over.
type Driver struct {
	// Name is the driver's name in database/sql.
	Name string
	// Postgres says that the database is PostgreSQL, and not SQLite.
	Postgres bool
	// Repeated says whether an error is a repeated key, and names the constraint
	// if the database does.
	Repeated func(error) (constraint string, repeated bool)
}

// DB is the server's one pool.
type DB struct {
	pool   *sql.DB
	driver Driver
}

// Open opens the pool at address and runs migrate on it. Only sqlite and
// postgres call it.
func Open(
	ctx context.Context, driver Driver, address string, migrate func(*sql.DB) error,
) (*DB, error) {
	pool, err := sql.Open(driver.Name, address)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if !driver.Postgres {
		// SQLite allows only one writer at a time.
		pool.SetMaxOpenConns(1)
	}

	err = errors.Join(pool.PingContext(ctx))
	if err == nil {
		err = migrate(pool)
	}

	if err != nil {
		return nil, errors.Join(err, pool.Close())
	}

	return &DB{pool: pool, driver: driver}, nil
}

// For returns the handle of one module.
func (db *DB) For(module string) *Handle { return &Handle{db: db, module: module} }

// Close releases the database's connections.
func (db *DB) Close() error {
	err := db.pool.Close()
	if err != nil {
		return fmt.Errorf("close database: %w", err)
	}

	return nil
}

// LimitConnections keeps the pool to most connections, and a caller waits for a
// free one. No program calls it: it's for tests that share a PostgreSQL server.
func (db *DB) LimitConnections(most int) { db.pool.SetMaxOpenConns(most) }

// Connected checks the live pool.
func (db *DB) Connected(ctx context.Context) bool { return db.pool.PingContext(ctx) == nil }
