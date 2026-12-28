// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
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
	name := fmt.Sprintf("store_%d", time.Now().UnixNano())

	create := "CREATE ROLE " + name + " LOGIN; CREATE SCHEMA AUTHORIZATION " + name // #nosec G202 -- The name is a number.

	_, err := admin.ExecContext(t.Context(), create)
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
	store := openStore(t, path)
	database := storetest.OpenSQL(t, "pgx", path)

	storetest.SecretAudit(t, store, database)
	storetest.Secrets(t, store, store, database)
	storetest.LLMProfiles(t, store, store)
	storetest.Deployment(t, store, openStore(t, path), openStore(t, emptySchema(t)), database)
	storetest.Connected(t, store)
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
	direct := postgres.Direct{
		DirectURL: address, URL: nowhere, PasswordFile: "", Log: slog.New(slog.DiscardHandler),
	}
	// The contract expects a refusal at once.
	lock, _, err := direct.WithWait(time.Nanosecond).Acquire(ctx)

	return lock, err
}

// logLines gets each line that a [postgres.Direct] logs.
type logLines chan string

func (l logLines) Write(line []byte) (int, error) {
	l <- string(line)

	return len(line), nil
}

// startWaiting starts to take a held lock, and returns once the start says that it waits.
// Its result comes on the channel, and the lines that it logs after that on lines.
func startWaiting(
	ctx context.Context, t *testing.T, direct postgres.Direct,
) (<-chan error, logLines) {
	t.Helper()

	lines, result := make(logLines, 100), make(chan error, 1)
	direct.Log = slog.New(slog.NewTextHandler(lines, nil))

	go func() {
		lock, _, err := direct.Acquire(ctx)
		if err == nil {
			err = lock.Release()
		}

		result <- err
	}()

	select {
	case line := <-lines:
		if !strings.Contains(line, "waiting up to 45 seconds") {
			t.Fatalf("logged %s", line)
		}
	case err := <-result:
		t.Fatalf("it didn't wait: %v", err)
	}

	return result, lines
}

// A start waits while another server holds the lock. It's refused if the holder stays, a
// stop or another failure ends the wait, and it gets the lock soon after the holder.
func TestServerLockWait(t *testing.T) {
	t.Parallel()

	const (
		// A pause between tries is a second, so a stop has to take less than that.
		atOnce, soon = 900 * time.Millisecond, 5 * time.Second
		twoTries     = 1500 * time.Millisecond
		refused      = "AFAKT_POSTGRES_DIRECT_URL, else AFAKT_POSTGRES_URL: " +
			"lock server: server-already-running: another afakt server uses this database"
	)

	path := emptySchema(t)

	holder, err := lockServer(t.Context(), path)
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	direct := postgres.Direct{DirectURL: path, URL: nowhere, PasswordFile: "", Log: nil}

	result, lines := startWaiting(t.Context(), t, direct)

	time.Sleep(twoTries)

	if len(result) != 0 || len(lines) != 0 {
		t.Fatalf("while the holder stays: %d results, %d lines", len(result), len(lines))
	}

	err = holder.Release()
	if err != nil {
		t.Fatal(err)
	}

	began := time.Now()

	if err = <-result; err != nil || time.Since(began) > soon {
		t.Errorf("after the holder: %v after %v", err, time.Since(began))
	}

	holder, err = lockServer(t.Context(), path)
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	defer func() { _ = holder.Release() }()

	result, lines = startWaiting(t.Context(), t, direct.WithWait(twoTries))
	if err = <-result; err == nil || err.Error() != refused || len(lines) != 0 {
		t.Errorf("the holder stays: %v, and %d more lines", err, len(lines))
	}

	ctx, stop := context.WithCancel(t.Context())
	result, _ = startWaiting(ctx, t, direct)
	began = time.Now()

	stop()

	if err = <-result; !errors.Is(err, records.ErrStopped) || time.Since(began) > atOnce {
		t.Errorf("a stop: %v after %v", err, time.Since(began))
	}

	result, _ = startWaiting(t.Context(), t, direct)
	// The path ends with the name of its role, which can't connect again after this.
	role, admin := path[strings.LastIndex(path, "=")+1:], os.Getenv("AFAKT_TEST_POSTGRES")

	_, err = storetest.OpenSQL(t, "pgx", admin).ExecContext(t.Context(), "ALTER ROLE "+role+" NOLOGIN") // #nosec G202
	if err != nil {
		t.Fatal(err)
	}

	began = time.Now()
	err = <-result

	if !strings.Contains(fmt.Sprint(err), "cannot open PostgreSQL database") || time.Since(began) > soon {
		t.Errorf("another failure: %v after %v", err, time.Since(began))
	}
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
