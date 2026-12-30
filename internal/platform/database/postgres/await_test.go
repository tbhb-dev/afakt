// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
)

// Short waits are meant to run out, and long ones never should. The workers
// start together, as they did when they hung.
const short, long, workers = 3 * time.Second, time.Minute, 8

func TestAwaitBeforeServer(t *testing.T) {
	t.Parallel()

	path := pgtest.Address(t)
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

	const newer = "INSERT INTO goose_db_version (version_id, is_applied) VALUES (99, true)"

	for change, want := range map[string]error{
		newer: database.ErrTooNew,
		"DELETE FROM goose_db_version WHERE version_id > 0": database.ErrTooOld,
	} {
		t.Run(change, func(t *testing.T) {
			t.Parallel()

			path := pgtest.Address(t)

			err := open(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}

			_, err = databasetest.OpenSQL(t, "pgx", path).ExecContext(t.Context(), change)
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

// A set that has no place in the order of times fails before any connection.
func TestRefusedSets(t *testing.T) {
	t.Parallel()

	const statement, at = "SELECT 1;", 20990101000001

	first := databasetest.Set(at, "taken", statement, statement)
	second := databasetest.Set(at, "taken_again", statement, statement)

	_, opened := postgres.Open(t.Context(), nowhere, first, second)
	_, connected := postgres.Connect(t.Context(), nowhere, "", first, second)
	awaited := postgres.Await(t.Context(), nowhere, "", time.Millisecond, first, second)

	for _, err := range []error{opened, connected, awaited} {
		if !errors.Is(err, database.ErrMigration) {
			t.Errorf("got %v, want %v", err, database.ErrMigration)
		}
	}
}

// The password file goes into an address that's a URL, and into no other.
func TestPasswordFile(t *testing.T) {
	t.Parallel()

	password := filepath.Join(t.TempDir(), "password")

	err := os.WriteFile(password, []byte("secret\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	const variable, refused = "AFAKT_POSTGRES_PASSWORD_FILE: ", "cannot open PostgreSQL database"

	for _, test := range []struct{ address, file, want string }{
		{nowhere, password, refused},
		{"host=127.0.0.1 port=1", password, refused},
		{nowhere, password + ".missing", variable},
	} {
		_, connected := postgres.Connect(t.Context(), test.address, test.file)
		awaited := postgres.Await(t.Context(), test.address, test.file, time.Millisecond)
		direct := postgres.Direct{DirectURL: "", URL: test.address, PasswordFile: test.file}
		_, _, locked := direct.Acquire(t.Context())

		for _, err := range []error{connected, awaited, locked} {
			if err == nil || !strings.Contains(err.Error(), test.want) ||
				strings.Contains(err.Error(), "secret") {
				t.Errorf("%s with %s: %v, want %q", test.address, test.file, err, test.want)
			}
		}
	}
}

// Await wants a row for each migration of its sets.
func TestAwaitSets(t *testing.T) {
	t.Parallel()

	const create = "CREATE TABLE others (id integer);"

	path := pgtest.Address(t)
	set := databasetest.Set(20990101000001, "create_others", create, create)

	err := open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	err = postgres.Await(t.Context(), path, "", short, set)
	if !errors.Is(err, database.ErrTooOld) {
		t.Errorf("before the server migrated the set: %v, want %v", err, database.ErrTooOld)
	}

	migrated := open(t.Context(), path, set)

	err = errors.Join(migrated, postgres.Await(t.Context(), path, "", short, set))
	if err != nil {
		t.Error(err)
	}
}

func TestStopWhileWaitingToMigrate(t *testing.T) {
	t.Parallel()

	path := pgtest.Address(t)
	// Another server has the turn to migrate.
	holder, err := databasetest.OpenSQL(t, "pgx", path).BeginTx(t.Context(), nil)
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

		direct := pgtest.Address(t)
		path := pooled(t, direct)

		// The server connects through PgBouncer too.
		err := open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}

		together(t, nil, func() error { return postgres.Await(t.Context(), path, "", long) })

		checkUnlocked(t, databasetest.OpenSQL(t, "pgx", direct))
	})

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		direct := pgtest.Address(t)
		path := pooled(t, direct)
		wait := func() error { return postgres.Await(t.Context(), path, "", short) }
		together(t, database.ErrTooOld, wait)

		pool := databasetest.OpenSQL(t, "pgx", direct)
		checkUnlocked(t, pool)
		checkNoTables(t, pool)
	})
}

func TestServerLockThroughPgBouncer(t *testing.T) {
	t.Parallel()

	direct := pgtest.Address(t)
	pooler := pooled(t, direct)

	named := postgres.Direct{DirectURL: pooler, URL: nowhere, PasswordFile: ""}
	only := postgres.Direct{DirectURL: "", URL: pooler, PasswordFile: ""}

	// A pooler can hand a second start the connection of the first.
	for range 2 {
		for _, start := range []postgres.Direct{named, only} {
			lock, _, err := start.Acquire(t.Context())
			if lock.Lock != nil || !errors.Is(err, ownership.ErrPooled) {
				t.Errorf("%+v through a pooler: %v, %v", start, lock, err)
			}
		}
	}

	checkUnlocked(t, databasetest.OpenSQL(t, "pgx", direct))
}

func checkNoTables(t *testing.T, pool *sql.DB) {
	t.Helper()

	var tables int

	const count = "SELECT count(*) FROM pg_tables WHERE schemaname = current_schema()"

	err := pool.QueryRowContext(t.Context(), count).Scan(&tables)
	if err != nil || tables != 0 {
		t.Fatalf("got %d tables, %v: want none", tables, err)
	}
}

// checkUnlocked expects no advisory lock on any connection of the test's role.
func checkUnlocked(t *testing.T, pool *sql.DB) {
	t.Helper()

	var locks int

	const count = `SELECT count(*) FROM pg_locks JOIN pg_stat_activity USING (pid)
		WHERE locktype = 'advisory' AND usename = current_user`

	err := pool.QueryRowContext(t.Context(), count).Scan(&locks)
	if err != nil || locks != 0 {
		t.Fatalf("got %d advisory locks, %v: want none", locks, err)
	}
}

// A database that refuses the connection fails the lock with the settings that name it.
func TestDirectUnreachable(t *testing.T) {
	t.Parallel()

	direct := postgres.Direct{DirectURL: "", URL: "postgres://127.0.0.1:1/db", PasswordFile: ""}

	lock, _, err := direct.Acquire(t.Context())
	if lock.Lock != nil || err == nil || !strings.Contains(err.Error(), "AFAKT_POSTGRES_URL") {
		t.Errorf("a database that refuses: %v, %v", lock, err)
	}
}
