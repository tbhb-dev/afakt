// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/domain/ownership"
)

// nowhere is the address of a database that refuses every connection.
const nowhere = "postgres://127.0.0.1:1/db"

// emptySchema creates a schema, which stands for a database, and returns a
// connection string for its owner, who isn't a superuser.
func emptySchema(t *testing.T) string {
	t.Helper()

	dsn := os.Getenv("AFAKT_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("set AFAKT_TEST_POSTGRES to a keyword connection string")
	}

	admin := storetest.OpenSQL(t, "pgx", dsn)

	number, err := rand.Int(rand.Reader, big.NewInt(math.MaxInt64))
	if err != nil {
		t.Fatal(err)
	}

	name := "store_" + number.String()

	create := "CREATE ROLE " + name + " LOGIN; CREATE SCHEMA AUTHORIZATION " + name // #nosec G202 -- The name is a number.

	_, err = admin.ExecContext(t.Context(), create)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		drop := "DROP SCHEMA " + name + " CASCADE; DROP ROLE " + name // #nosec G202 -- The name is a number.

		_, err := admin.ExecContext(context.Background(), drop)
		if err != nil {
			t.Error(err)
		}
	})

	// The new role has no database of its own, so name the admin's.
	var database string

	err = admin.QueryRowContext(t.Context(), "SELECT current_database()").Scan(&database)
	if err != nil {
		t.Fatal(err)
	}

	return dsn + " dbname=" + database + " user=" + name + " search_path=" + name
}

// open goes through Connect, which must report schema errors.
func open(ctx context.Context, path string) error {
	store, err := postgres.Connect(ctx, path, "")
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	return errors.Join(store.Close())
}

func openStore(t *testing.T, path string) postgres.Store {
	t.Helper()

	store, err := postgres.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		err := store.Close()
		if err != nil {
			t.Error(err)
		}
	})

	return store
}

func TestStore(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)
	storetest.WorkerReports(t, openStore(t, path), openStore(t, path), "pgx", path)

	store := openStore(t, path)
	database := storetest.OpenSQL(t, "pgx", path)

	storetest.WorkerList(t, store, database)
	storetest.WorkerRemoval(t, store, openStore(t, path), database)
	storetest.WorkerRemovalOrders(t, store, database)
	storetest.WorkerChanges(t, store, openStore(t, path), database)
	storetest.Workers(t, database, storetest.PostgresWorkerColumns)
	storetest.Workloads(t, store, database, true)
	storetest.StartStatus(t, store, database, true)
	storetest.Content(t, store, database, true)
	storetest.Outputs(t, store, database, true)
	storetest.OutputParts(t, store, database, true)
	storetest.Lifecycle(t, store, database, true)
	storetest.Claims(t, store, openStore(t, path), database, true)
	storetest.SecretAudit(t, store, database)
	storetest.SecretValues(t, store, database)
	storetest.Secrets(t, store, store, database)
	storetest.LLMProfiles(t, store, store)
	storetest.Deployment(t, store, openStore(t, path), openStore(t, emptySchema(t)), database)
	storetest.Connected(t, store)
	storetest.BlockedReport(t, openStore(t, path), "pgx", path)
}

func TestProperties(t *testing.T) {
	t.Parallel()

	path := emptySchema(t) + " synchronous_commit=off"
	database := storetest.OpenSQL(t, "pgx", path)
	storetest.Properties(t, openStore(t, path), openStore(t, path), database)
}

func TestMigrations(t *testing.T) {
	t.Parallel()

	storetest.Migrations(t, postgres.Migrations(), func(t *testing.T) (func() error, *sql.DB) {
		t.Helper()

		path := emptySchema(t)

		return func() error { return open(t.Context(), path) }, storetest.OpenSQL(t, "pgx", path)
	})
}

func TestKeySecrets(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)
	storetest.KeySecrets(t, func() storetest.KeyStore {
		store, err := postgres.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}

		return store
	})
}

func TestKeyTypeMigration(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)
	storetest.KeyTypeMigration(t, postgres.Migrations(), storetest.OpenSQL(t, "pgx", path),
		func() error { return open(t.Context(), path) })
}

func TestMigrationLockTimeout(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)
	database := storetest.OpenSQL(t, "pgx", path)

	// Migration 12 changes a table that a reader still holds.
	storetest.MigrateTo(t, postgres.Migrations(), 11, database)

	reader, err := database.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = reader.Rollback() }()

	_, err = reader.ExecContext(t.Context(), "SELECT FROM secret_audit_events")
	if err != nil {
		t.Fatal(err)
	}

	const reason = "0012_allow_profile_load_audit.up.sql: " +
		"ERROR: canceling statement due to lock timeout (SQLSTATE 55P03)"

	impatient := path + " lock_timeout=100"

	err = open(t.Context(), impatient)
	if err == nil || !strings.HasSuffix(err.Error(), "migrate database: "+reason) {
		t.Fatalf("got %v, want %s", err, reason)
	}

	var version int

	const recorded = "SELECT version FROM schema_migrations"

	err = database.QueryRowContext(t.Context(), recorded).Scan(&version)
	if err != nil || version != 11 {
		t.Fatalf("recorded %d after the failure, want 11: %v", version, err)
	}

	err = errors.Join(reader.Rollback(), open(t.Context(), impatient))
	if err != nil {
		t.Fatalf("the start after the lock ended: %v", err)
	}
}

//nolint:ireturn // The contract takes the lock of any database.
func lockServer(ctx context.Context, address string) (app.Lock, error) {
	direct := postgres.Direct{DirectURL: address, URL: nowhere, PasswordFile: ""}
	lock, _, err := direct.Acquire(ctx)

	return lock, err
}

func TestServerLockHolder(t *testing.T) {
	t.Parallel()

	storetest.HoldServerLock(t, lockServer)
}

func TestServerLock(t *testing.T) {
	t.Parallel()

	storetest.ServerLock(t, lockServer, emptySchema(t))
}

func TestServerLockLost(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)

	first, err := lockServer(t.Context(), path)
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	// The role may end its own sessions, and waits here for the end.
	const end = `SELECT pg_terminate_backend(pid, 5000) FROM pg_locks
		JOIN pg_stat_activity USING (pid) WHERE locktype = 'advisory' AND usename = current_user`

	_, err = storetest.OpenSQL(t, "pgx", path).ExecContext(t.Context(), end)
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
		path := emptySchema(t)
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

// The default level of these stores' transactions is the strictest one, which the
// store doesn't take for a new project.
const strictest = " synchronous_commit=off default_transaction_isolation=serializable"

func TestProjects(t *testing.T) {
	t.Parallel()

	path := emptySchema(t) + strictest
	storetest.Projects(t, openStore(t, path), storetest.OpenSQL(t, "pgx", path), true)
}

func TestProjectProperties(t *testing.T) {
	t.Parallel()

	path := emptySchema(t) + strictest
	database := storetest.OpenSQL(t, "pgx", path)
	storetest.ProjectProperties(t, openStore(t, path), openStore(t, path), database)
}

func TestHistoryCoverage(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)
	openStore(t, path)
	storetest.HistoryCoverage(t, storetest.OpenSQL(t, "pgx", path), true)
}

func TestProjectWriter(t *testing.T) {
	t.Parallel()

	storetest.HoldProject(t, postgres.Open)
}

// The address has no option, so the store has the server's settings for durability.
func TestProjectSurvives(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)
	storetest.ProjectSurvives(t, postgres.Open, path, storetest.OpenSQL(t, "pgx", path))
}
