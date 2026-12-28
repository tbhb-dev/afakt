// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

const latestMigration = 19

const defaultProject = "project_01kc000000e008000000000001"

// failure is the whole error: the file, then the database's reason, and no SQL.
var failure = regexp.MustCompile(
	`^[a-z: ]+: migrate database: 0006_create_workload_execs\.up\.sql: [A-Za-z: ]+` +
		`"?workload_execs_workload_id_created_at_idx"? already exists \([A-Z0-9 ]+\)$`,
)

// EmptyDatabase creates a database and returns how to open a store on it, with
// a second connection to look at what the store left.
type EmptyDatabase func(t *testing.T) (open func() error, database *sql.DB)

// Migrations checks that opening records each migration once, and that a failed
// one leaves nothing behind, so that a later open works.
func Migrations(t *testing.T, migrations fs.FS, empty EmptyDatabase) {
	t.Helper()

	t.Run("numbers the files without gaps", func(t *testing.T) {
		t.Parallel()

		checkNumbers(t, migrations)
	})

	t.Run("records each migration once", func(t *testing.T) {
		t.Parallel()

		open, database := empty(t)
		// A second run of any migration would fail: none tolerates its own work.
		for range 2 {
			must(t, open())
			checkRecord(t, database)
		}

		var project string

		must(t, database.QueryRowContext(t.Context(), "SELECT name FROM projects").Scan(&project))

		if project != "default" {
			t.Errorf("first project: got %q, want default", project)
		}

		for _, table := range []string{
			"workers", "workspaces", "workloads", "workload_execs", "outbox_messages",
			"idempotency_keys",
		} {
			checkAbsent(t, database, table)
		}
	})

	t.Run("tries a failed migration again", func(t *testing.T) {
		t.Parallel()

		open, database := empty(t)
		// The migration creates its table, then finds its index's name taken.
		execute(t, database, "CREATE TABLE blocker (id integer)")

		const index = "CREATE INDEX workload_execs_workload_id_created_at_idx ON blocker (id)"

		execute(t, database, index)

		err := open()
		if err == nil || !failure.MatchString(err.Error()) {
			t.Fatalf("got %v, want an error like %s", err, failure)
		}

		// The files before it worked, and don't stay either.
		for _, table := range []string{"schema_migrations", "projects", "workload_execs"} {
			checkAbsent(t, database, table)
		}

		execute(t, database, "DROP TABLE blocker")
		must(t, open())
		checkRecord(t, database)
	})
}

type connection interface {
	Connected(ctx context.Context) bool
	Close() error
}

// Connected closes a store, and expects it to say that its database is gone.
func Connected(t *testing.T, store connection) {
	t.Helper()

	before := store.Connected(t.Context())
	must(t, store.Close())

	if after := store.Connected(t.Context()); !before || after {
		t.Fatalf("Connected() = %t while open, %t once closed", before, after)
	}
}

// OpenSQL opens a test fixture connection and registers its cleanup.
func OpenSQL(t *testing.T, driver, path string) *sql.DB {
	t.Helper()

	database, err := sql.Open(driver, path)
	must(t, err)

	t.Cleanup(func() { must(t, database.Close()) })

	return database
}

func execute(t *testing.T, database *sql.DB, statement string) {
	t.Helper()

	_, err := database.ExecContext(t.Context(), statement)
	must(t, err)
}

// checkNumbers expects each file's number to be its place, which counts as its
// version.
func checkNumbers(t *testing.T, migrations fs.FS) {
	t.Helper()

	files, err := fs.Glob(migrations, "migrations/*")
	must(t, err)

	for index, file := range files {
		want := fmt.Sprintf("migrations/%04d_", index+1)
		if !strings.HasPrefix(file, want) {
			t.Fatalf("got %s, want %s*", file, want)
		}
	}

	if len(files) != latestMigration {
		t.Fatalf("got %d files, want %d", len(files), latestMigration)
	}
}

func checkRefusal(t *testing.T, err error, want string) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want an error about %q", err, want)
	}
}

// checkRecord expects a database with every migration.
func checkRecord(t *testing.T, database *sql.DB) {
	t.Helper()

	var version int

	const query = "SELECT version FROM schema_migrations"
	must(t, database.QueryRowContext(t.Context(), query).Scan(&version))

	if version != latestMigration {
		t.Fatalf("recorded %d, want %d", version, latestMigration)
	}
}

func checkAbsent(t *testing.T, database *sql.DB, table string) {
	t.Helper()

	// #nosec G202 -- The tests name the tables.
	rows, err := database.QueryContext(t.Context(), "SELECT 1 FROM "+table)
	if err != nil {
		return
	}

	defer func() { must(t, rows.Close()) }()

	must(t, rows.Err())
	t.Fatalf("table %s exists", table)
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
