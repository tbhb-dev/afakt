// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package databasetest

import (
	"database/sql"
	"errors"
	"io/fs"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"go.tbhb.dev/afakt/internal/platform/database"
)

// failure is the whole error: the file, then the database's reason, and no SQL.
var failure = regexp.MustCompile(
	`^[a-z: ]+: migrate database: 0005_create_blocked\.up\.sql: [A-Za-z: ]+` +
		`"?taken"? already exists \([A-Z0-9 ]+\)$`,
)

// The queries of the two tables that every database gets.
const noRecord, noDeployment = "SELECT 1 FROM schema_migrations", "SELECT 1 FROM deployments"

// Migrations checks that opening records each migration once, that a failed one
// leaves nothing behind, so that a later open works, and which sets it refuses.
func Migrations(t *testing.T, empty Empty) {
	t.Helper()

	for name, check := range map[string]func(*testing.T, Empty){
		"applies sets with a gap, each file once": checkOnce,
		"tries a failed migration again":          checkFailed,
		"refuses a newer database":                checkNewer,
		"refuses sets that it can't order":        checkRefused,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t, empty)
		})
	}
}

func checkOnce(t *testing.T, empty Empty) {
	t.Helper()

	open, inspect := empty(t)
	// A second run of any migration would fail: none tolerates its own work. The
	// last open has one more set, and applies only that one.
	for _, run := range []struct {
		sets    []fs.FS
		version int
	}{
		{[]fs.FS{records()}, recordsNumber},
		{[]fs.FS{records()}, recordsNumber},
		{[]fs.FS{events(), records()}, eventsNumber},
		{[]fs.FS{records(), events()}, eventsNumber},
	} {
		db, err := open(run.sets...)
		must(t, err)
		must(t, db.Close())
		checkRecord(t, inspect, run.version)
	}

	execute(t, inspect, countRecords)
	execute(t, inspect, countEvents)
}

func checkFailed(t *testing.T, empty Empty) {
	t.Helper()

	open, inspect := empty(t)
	// The migration creates its table, then finds its index's name taken.
	execute(t, inspect, "CREATE TABLE blocker (id integer)")
	execute(t, inspect, "CREATE INDEX taken ON blocker (id)")

	const blocked = `CREATE TABLE blocked (id integer); CREATE INDEX taken ON blocked (id)`

	sets := []fs.FS{records(), Set(eventsNumber, "create_blocked", blocked, blocked)}

	_, err := open(sets...)
	if err == nil || !failure.MatchString(err.Error()) {
		t.Fatalf("got %v, want an error like %s", err, failure)
	}

	// The files before it worked, and don't stay either.
	checkAbsent(t, inspect, noRecord, noDeployment, countRecords, "SELECT 1 FROM blocked")

	execute(t, inspect, "DROP TABLE blocker")

	db, err := open(sets...)
	must(t, err)
	must(t, db.Close())
	checkRecord(t, inspect, eventsNumber)
}

func checkNewer(t *testing.T, empty Empty) {
	t.Helper()

	open, inspect := empty(t)

	db, err := open(records(), events())
	must(t, err)
	must(t, db.Close())

	_, err = open(records())
	if !errors.Is(err, database.ErrTooNew) {
		t.Errorf("fewer sets than the database has: %v, want %v", err, database.ErrTooNew)
	}

	checkRecord(t, inspect, eventsNumber)
}

func checkRefused(t *testing.T, empty Empty) {
	t.Helper()

	const create = "CREATE TABLE others (id integer)"

	open, inspect := empty(t)

	for want, sets := range map[string][]fs.FS{
		"0002_create_records.up.sql and 0002_create_others.up.sql have one number": {
			records(), Set(recordsNumber, "create_others", create, create),
		},
		"have one number": {Set(1, "create_others", create, create)},
		"isn't NNNN_name.up.sql": {
			Set(0, "create_others", create, create),
		},
		"create_others.sql isn't NNNN_name.up.sql": {fstest.MapFS{
			"sqlite/create_others.sql":     mapFile(create),
			"postgresql/create_others.sql": mapFile(create),
		}},
		"a set has no files": {fstest.MapFS{"0002_create_others.up.sql": mapFile(create)}},
	} {
		_, err := open(sets...)

		refused := errors.Is(err, database.ErrMigration)
		if err == nil || !refused || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want a refusal with %q", err, want)
		}
	}

	checkAbsent(t, inspect, noRecord, noDeployment)
}

// checkRecord expects one record of the version.
func checkRecord(t *testing.T, inspect *sql.DB, want int) {
	t.Helper()

	var rows, version int

	const query = "SELECT count(*), max(version) FROM schema_migrations"

	must(t, inspect.QueryRowContext(t.Context(), query).Scan(&rows, &version))

	if rows != 1 || version != want {
		t.Fatalf("recorded %d in %d rows, want %d in one", version, rows, want)
	}
}

// checkAbsent expects each query to fail, because its table doesn't exist.
func checkAbsent(t *testing.T, inspect *sql.DB, queries ...string) {
	t.Helper()

	for _, query := range queries {
		if runs(t, inspect, query) {
			t.Errorf("%s: the table exists", query)
		}
	}
}

// runs says whether the database takes the query.
func runs(t *testing.T, inspect *sql.DB, query string) bool {
	t.Helper()

	rows, err := inspect.QueryContext(t.Context(), query)
	if err != nil {
		return false
	}

	defer func() { must(t, rows.Close()) }()

	must(t, rows.Err())

	return true
}

// Connected closes a database, and expects it to say that it's gone.
func Connected(t *testing.T, empty Empty) {
	t.Helper()

	open, _ := empty(t)

	opened, err := open()
	must(t, err)

	before := opened.Connected(t.Context())
	must(t, opened.Close())

	if after := opened.Connected(t.Context()); !before || after {
		t.Fatalf("Connected() = %t while open, %t once closed", before, after)
	}
}
