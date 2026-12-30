// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package databasetest

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
)

// Empty creates a database without any table. It returns how to open it with
// the migrations of some sets, and a second connection to look at what an open
// left.
type Empty func(t *testing.T) (open func(sets ...fs.FS) (*database.DB, error), inspect *sql.DB)

// Set is a module's migrations with one migration, as a file for each database.
// at is the time in the file's name, and sqlite and postgresql are statements
// that each end with a semicolon.
func Set(at int64, name, sqlite, postgresql string) fs.FS {
	file := fmt.Sprintf("%d_%s.sql", at, name)

	return fstest.MapFS{
		"sqlite/" + file:     mapFile(sqlite),
		"postgresql/" + file: mapFile(postgresql),
	}
}

func mapFile(statements string) *fstest.MapFile {
	data := []byte("-- +goose Up\n" + statements + "\n")

	return &fstest.MapFile{Data: data, Mode: 0, ModTime: time.Time{}, Sys: nil}
}

// The times of the modules' migrations, all later than this package's own. One
// that merges late gets lateTime, between those of the other two.
const recordsTime, lateTime, eventsTime int64 = 20990101000001, 20990101000002, 20990101000003

const recordColumns = `id TEXT NOT NULL CONSTRAINT records_pkey PRIMARY KEY,
	name TEXT NOT NULL CONSTRAINT records_name_key UNIQUE`

// records is a module's table of records.
func records() fs.FS {
	const create = "CREATE TABLE records (" + recordColumns

	return Set(recordsTime, "create_records",
		create+", changed_at TEXT);", create+", changed_at timestamptz);")
}

// events stands for an outbox, as a later migration.
func events() fs.FS {
	const create = "CREATE TABLE events (record_id TEXT NOT NULL);"

	return Set(eventsTime, "create_events", create, create)
}

// notes is another module's table, whose migration is earlier than that of
// events.
func notes() fs.FS {
	const create = "CREATE TABLE notes (record_id TEXT NOT NULL);"

	return Set(lateTime, "create_notes", create, create)
}

// OpenSQL opens a second connection for a test, and closes it at the test's end.
func OpenSQL(t *testing.T, driver, path string) *sql.DB {
	t.Helper()

	pool, err := sql.Open(driver, path)
	must(t, err)

	t.Cleanup(func() { must(t, pool.Close()) })

	return pool
}

// opened opens an empty database with the sets, and closes it at the test's end.
func opened(t *testing.T, empty Empty, sets ...fs.FS) (*database.DB, *sql.DB) {
	t.Helper()

	open, inspect := empty(t)

	db, err := open(sets...)
	must(t, err)

	t.Cleanup(func() { must(t, db.Close()) })

	return db, inspect
}

func execute(t *testing.T, pool *sql.DB, statement string) {
	t.Helper()

	_, err := pool.ExecContext(t.Context(), statement)
	must(t, err)
}

const countRecords, countEvents = "SELECT count(*) FROM records", "SELECT count(*) FROM events"

const countNotes = "SELECT count(*) FROM notes"

// count returns what a query that counts rows finds.
func count(ctx context.Context, t *testing.T, querier database.Querier, query string) int {
	t.Helper()

	var rows int

	must(t, querier.QueryRowContext(ctx, query).Scan(&rows))

	return rows
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
