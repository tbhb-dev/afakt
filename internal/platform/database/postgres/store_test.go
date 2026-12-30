// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
)

// nowhere is the address of a database that refuses every connection.
const nowhere = "postgres://127.0.0.1:1/db"

// open goes through Connect, which must report schema errors.
func open(ctx context.Context, path string, sets ...fs.FS) error {
	db, err := postgres.Connect(ctx, path, "", sets...)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	return errors.Join(db.Close())
}

// empty opens one new database, as often as a check wants to.
func empty(t *testing.T) (func(...fs.FS) (*database.DB, error), *sql.DB) {
	t.Helper()

	// Nothing here has to survive a failure of the machine.
	path := pgtest.Address(t) + " synchronous_commit=off"
	open := func(sets ...fs.FS) (*database.DB, error) {
		db, err := postgres.Connect(t.Context(), path, "", sets...)
		if err != nil {
			return nil, fmt.Errorf("open: %w", err)
		}

		return db, nil
	}

	return open, databasetest.OpenSQL(t, "pgx", path)
}

func TestMigrations(t *testing.T) {
	t.Parallel()

	databasetest.Migrations(t, empty)
}

func TestTransactions(t *testing.T) {
	t.Parallel()

	databasetest.Transactions(t, empty)
}

func TestValues(t *testing.T) {
	t.Parallel()

	databasetest.Values(t, empty, true)
}

func TestDeployment(t *testing.T) {
	t.Parallel()

	databasetest.Deployment(t, empty)
}

func TestConnected(t *testing.T) {
	t.Parallel()

	databasetest.Connected(t, empty)
}

// A transaction has READ COMMITTED, whatever the database's default is.
func TestIsolation(t *testing.T) {
	t.Parallel()

	path := pgtest.Address(t) + " default_transaction_isolation=serializable"

	opened, err := postgres.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = opened.Close() })

	handle := opened.For("mine")

	err = handle.InTx(t.Context(), func(ctx context.Context) error {
		transaction, err := handle.Tx(ctx)
		if err != nil {
			return fmt.Errorf("get transaction: %w", err)
		}

		var level string

		err = transaction.QueryRowContext(ctx, "SHOW transaction_isolation").Scan(&level)
		if level != "read committed" {
			t.Errorf("the transaction has %q: %v", level, err)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Direct opens the database at URL, and names no file.
func TestDirectOpen(t *testing.T) {
	t.Parallel()

	direct := postgres.Direct{DirectURL: "", URL: pgtest.Address(t), PasswordFile: ""}

	opened, path, err := direct.Open(t.Context())
	if err != nil || path != "" {
		t.Fatalf("path %q, %v", path, err)

		return // For the nil analyzer.
	}

	err = opened.Close()
	if err != nil {
		t.Error(err)
	}
}

// Migration 2 changes a table that a reader still holds.
func TestMigrationLockTimeout(t *testing.T) {
	t.Parallel()

	path := pgtest.Address(t)
	pool := databasetest.OpenSQL(t, "pgx", path)

	err := open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	const change = "ALTER TABLE deployments ADD COLUMN note text"

	set := databasetest.Set(2, "add_note", change, change)

	reader, err := pool.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = reader.Rollback() }()

	_, err = reader.ExecContext(t.Context(), "SELECT FROM deployments")
	if err != nil {
		t.Fatal(err)
	}

	const reason = "0002_add_note.up.sql: " +
		"ERROR: canceling statement due to lock timeout (SQLSTATE 55P03)"

	impatient := path + " lock_timeout=100"

	err = open(t.Context(), impatient, set)
	if err == nil || !strings.HasSuffix(err.Error(), "migrate database: "+reason) {
		t.Fatalf("got %v, want %s", err, reason)
	}

	var version int

	const recorded = "SELECT version FROM schema_migrations"

	err = pool.QueryRowContext(t.Context(), recorded).Scan(&version)
	if err != nil || version != 1 {
		t.Fatalf("recorded %d after the failure, want 1: %v", version, err)
	}

	err = errors.Join(reader.Rollback(), open(t.Context(), impatient, set))
	if err != nil {
		t.Fatalf("the start after the lock ended: %v", err)
	}
}

//nolint:ireturn // The shared PostgreSQL lock checks accept any kind of lock.
func lockServer(ctx context.Context, address string) (ownership.Lock, error) {
	direct := postgres.Direct{DirectURL: address, URL: nowhere, PasswordFile: ""}
	lock, _, err := direct.Acquire(ctx)

	return lock, err
}

func TestServerLockHolder(t *testing.T) {
	t.Parallel()

	databasetest.HoldServerLock(t, lockServer)
}

func TestServerLock(t *testing.T) {
	t.Parallel()

	databasetest.ServerLock(t, lockServer, pgtest.Address(t))
}

func TestServerLockLost(t *testing.T) {
	t.Parallel()

	path := pgtest.Address(t)

	first, err := lockServer(t.Context(), path)
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	// The role may end its own sessions, and waits here for the end.
	const end = `SELECT pg_terminate_backend(pid, 5000) FROM pg_locks
		JOIN pg_stat_activity USING (pid) WHERE locktype = 'advisory' AND usename = current_user`

	_, err = databasetest.OpenSQL(t, "pgx", path).ExecContext(t.Context(), end)
	if err != nil {
		t.Fatal(err)
	}

	next, err := lockServer(t.Context(), path)
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	err = first.Held(t.Context())
	if !errors.Is(err, ownership.ErrServerLockLost) {
		t.Errorf("the first server: %v", err)
	}

	err = errors.Join(next.Held(t.Context()), first.Release(), next.Release())
	if err != nil {
		t.Error(err)
	}
}

func TestConcurrentOpen(t *testing.T) {
	t.Parallel()

	for range 5 {
		path := pgtest.Address(t)
		start, results := make(chan struct{}), make(chan error)

		const servers = 2
		for range servers {
			go func() {
				<-start

				results <- open(t.Context(), path)
			}()
		}

		close(start)

		for range servers {
			err := <-results
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}
