// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"testing"
)

// The sixth migration is the one that the failure test stops.
const latestMigration, failedMigration = 16, 6

// failure is the whole error: the file, then the database's reason, and no SQL.
var failure = regexp.MustCompile(
	`^[a-z: ]+: migrate database: 0006_create_workload_execs\.up\.sql: [A-Za-z: ]+` +
		`"?workload_execs_workload_id_created_at_idx"? already exists \([A-Z0-9 ]+\)$`,
)

// EmptyDatabase creates a database and returns how to open a store on it, with
// a second connection to look at what the store left.
type EmptyDatabase func(t *testing.T) (open func() error, database *sql.DB)

// Migrations checks that opening records each migration once, and that a failed
// one stops later opens.
func Migrations(t *testing.T, empty EmptyDatabase) {
	t.Helper()

	t.Run("records each migration once", func(t *testing.T) {
		t.Parallel()

		open, database := empty(t)
		// A second run of any migration would fail: none tolerates its own work.
		for range 2 {
			must(t, open())
			checkRecord(t, database, latestMigration, false)
		}
	})

	t.Run("stops at a failed migration", func(t *testing.T) {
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

		checkFailure(t, database)
		execute(t, database, "DROP TABLE blocker")
		checkRefusal(t, open(), "Dirty database version 6")
		checkFailure(t, database)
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

func execute(t *testing.T, database *sql.DB, statement string, values ...any) {
	t.Helper()

	_, err := database.ExecContext(t.Context(), statement, values...)
	must(t, err)
}

func checkRefusal(t *testing.T, err error, want string) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want an error about %q", err, want)
	}
}

// checkFailure expects the sixth migration to have left nothing but its record.
func checkFailure(t *testing.T, database *sql.DB) {
	t.Helper()

	checkRecord(t, database, failedMigration, true)
	checkAbsent(t, database, "workload_execs")
	checkAbsent(t, database, "outbox_messages")
}

func checkRecord(t *testing.T, database *sql.DB, version int, dirty bool) {
	t.Helper()

	var (
		gotVersion int
		gotDirty   bool
	)

	const query = "SELECT version, dirty FROM schema_migrations"
	must(t, database.QueryRowContext(t.Context(), query).Scan(&gotVersion, &gotDirty))

	if gotVersion != version || gotDirty != dirty {
		t.Fatalf("recorded %d, dirty %t: want %d, dirty %t", gotVersion, gotDirty, version, dirty)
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
