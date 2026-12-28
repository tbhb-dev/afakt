// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

// Short waits are meant to run out, and long ones never should. The workers
// start together, as they did when they hung.
const short, long, workers, update = 3 * time.Second, time.Minute, 8, "UPDATE schema_migrations "

func TestAwaitBeforeServer(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)
	checkStops(t, func(ctx context.Context) error { return postgres.Await(ctx, path, "", long) })

	result := make(chan error, 1)

	go func() { result <- postgres.Await(t.Context(), path, "", long) }()

	select {
	case err := <-result:
		t.Fatalf("the worker didn't wait: %v", err)
	case <-time.After(short):
	}

	err := open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	err = <-result
	if err != nil {
		t.Fatal(err)
	}
}

func TestAwaitRefusals(t *testing.T) {
	t.Parallel()

	for change, want := range map[string]error{
		"SET version = 99": records.ErrTooNew,
		"SET version = 7":  records.ErrTooOld,
	} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()

			path := emptySchema(t)

			err := open(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}

			_, err = storetest.OpenSQL(t, "pgx", path).ExecContext(t.Context(), update+change)
			if err != nil {
				t.Fatal(err)
			}

			err = postgres.Await(t.Context(), path, "", short)
			if !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
		})
	}
}

// Without a PostgreSQL, both say so and leave out the address, which can contain a
// password.
func TestUnreachable(t *testing.T) {
	t.Parallel()

	const address, want = "host=127.0.0.1 port=1", "cannot open PostgreSQL database"

	_, connected := postgres.Connect(t.Context(), address, "")
	awaited := postgres.Await(t.Context(), address, "", time.Millisecond)

	for _, err := range []error{connected, awaited} {
		if err == nil || err.Error() != want {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

func TestStopWhileWaitingToMigrate(t *testing.T) {
	t.Parallel()

	path := emptySchema(t)
	// Another server has the turn to migrate.
	holder, err := storetest.OpenSQL(t, "pgx", path).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = holder.Rollback() }()

	const lock = `SELECT pg_advisory_xact_lock(
		hashtextextended('afakt.migrate.' || current_schema(), 0))`

	_, err = holder.ExecContext(t.Context(), lock)
	if err != nil {
		t.Fatal(err)
	}

	checkStops(t, func(ctx context.Context) error { return open(ctx, path) })
}

// checkStops expects wait to be still waiting, then to end when it's stopped.
func checkStops(t *testing.T, wait func(context.Context) error) {
	t.Helper()

	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	result := make(chan error, 1)

	go func() { result <- wait(ctx) }()

	select {
	case err := <-result:
		t.Fatalf("it didn't wait: %v", err)
	case <-time.After(short):
	}

	stop()

	select {
	case err := <-result:
		if err == nil {
			t.Fatal("a stopped wait succeeded")
		}
	case <-time.After(short):
		t.Fatal("it ignored the stop")
	}
}

// pooled returns how to reach the database of path through PgBouncer.
func pooled(t *testing.T, path string) string {
	t.Helper()

	pooler := os.Getenv("AFAKT_TEST_PGBOUNCER")
	if pooler == "" {
		t.Skip("set AFAKT_TEST_PGBOUNCER to reach PgBouncer in transaction mode")
	}

	// The role's name is its schema, which the default search path finds.
	_, names, _ := strings.Cut(path, " dbname=")
	names, _, _ = strings.Cut(names, " search_path=")

	return pooler + " dbname=" + names
}

// together runs open as each of the workers and expects want from all of them.
func together(t *testing.T, want error, open func() error) {
	t.Helper()

	start, results := make(chan struct{}), make(chan error)

	for range workers {
		go func() {
			<-start

			results <- open()
		}()
	}

	close(start)

	for range workers {
		err := <-results
		if !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
	}
}

func TestWorkersThroughPgBouncer(t *testing.T) {
	t.Parallel()

	t.Run("migrated", func(t *testing.T) {
		t.Parallel()

		direct := emptySchema(t)
		path := pooled(t, direct)

		// The server connects through PgBouncer too.
		err := open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}

		together(t, nil, func() error { return postgres.Await(t.Context(), path, "", long) })

		checkUnlocked(t, storetest.OpenSQL(t, "pgx", direct))
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		direct := emptySchema(t)
		path := pooled(t, direct)
		wait := func() error { return postgres.Await(t.Context(), path, "", short) }
		together(t, records.ErrTooOld, wait)

		database := storetest.OpenSQL(t, "pgx", direct)
		checkUnlocked(t, database)
		checkNoTables(t, database)
	})
}

func TestServerLockThroughPgBouncer(t *testing.T) {
	t.Parallel()

	direct := emptySchema(t)
	pooler := pooled(t, direct)

	// A pooler can hand a second start the connection of the first.
	for range 2 {
		_, err := lockServer(t.Context(), pooler)
		if err == nil || !strings.Contains(err.Error(), "without a pooler") {
			t.Errorf("a direct address with a pooler: %v", err)
		}

		var logged strings.Builder

		only := postgres.Direct{
			DirectURL: "", URL: pooler, PasswordFile: "",
			Log: slog.New(slog.NewTextHandler(&logged, nil)),
		}

		lock, _, err := only.Acquire(t.Context())
		if lock != nil || err != nil ||
			!strings.Contains(logged.String(), "set AFAKT_POSTGRES_DIRECT_URL") {
			t.Errorf("only a pooler: %v, %v, log %s", lock, err, &logged)
		}
	}

	checkUnlocked(t, storetest.OpenSQL(t, "pgx", direct))
}

func checkNoTables(t *testing.T, database *sql.DB) {
	t.Helper()

	var tables int

	const count = "SELECT count(*) FROM pg_tables WHERE schemaname = current_schema()"

	err := database.QueryRowContext(t.Context(), count).Scan(&tables)
	if err != nil || tables != 0 {
		t.Fatalf("got %d tables, %v: want none", tables, err)
	}
}

// checkUnlocked expects no advisory lock on any connection of the test's role.
func checkUnlocked(t *testing.T, database *sql.DB) {
	t.Helper()

	var locks int

	const count = `SELECT count(*) FROM pg_locks JOIN pg_stat_activity USING (pid)
		WHERE locktype = 'advisory' AND usename = current_user`

	err := database.QueryRowContext(t.Context(), count).Scan(&locks)
	if err != nil || locks != 0 {
		t.Fatalf("got %d advisory locks, %v: want none", locks, err)
	}
}

// A database that refuses the connection fails the lock with the settings that name it.
func TestDirectUnreachable(t *testing.T) {
	t.Parallel()

	direct := postgres.Direct{
		DirectURL: "", URL: "postgres://127.0.0.1:1/db", PasswordFile: "",
		Log: slog.New(slog.DiscardHandler),
	}

	lock, _, err := direct.Acquire(t.Context())
	if lock != nil || err == nil || !strings.Contains(err.Error(), "AFAKT_POSTGRES_URL") {
		t.Errorf("a database that refuses: %v, %v", lock, err)
	}
}
