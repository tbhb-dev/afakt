// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package databasetest

import (
	"database/sql"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.tbhb.dev/afakt/internal/platform/database"
)

// mistake is the whole error: the file, then the database's reason, and no SQL.
var mistake = regexp.MustCompile(
	`^[a-z: ]+: migrate database: 20990101000003_create_blocked\.sql: [A-Za-z: ]+` +
		`[^\n]*syntax error[^\n]*\([A-Z0-9 ]+\)$`,
)

// The queries of the two tables that every database gets.
const noRecord, noDeployment = "SELECT 1 FROM goose_db_version", "SELECT 1 FROM deployments"

// Migrations checks that opening applies each file once, also one that merged
// late, that a failed one leaves nothing of itself behind, and which databases
// and sets it refuses.
func Migrations(t *testing.T, empty Empty) {
	t.Helper()

	for name, check := range map[string]func(*testing.T, Empty){
		"applies each file to an empty database, once": checkOnce,
		"applies a file that merged late":              checkLate,
		"goes on after a mistake in a file":            checkFailed,
		"refuses a newer database":                     checkNewer,
		"refuses sets that it can't order":             checkRefused,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t, empty)
		})
	}
}

// openWith opens the database with the sets and closes it, as one start does.
func openWith(t *testing.T, open func(...fs.FS) (*database.DB, error), sets ...fs.FS) {
	t.Helper()

	db, err := open(sets...)
	must(t, err)
	must(t, db.Close())
}

func checkOnce(t *testing.T, empty Empty) {
	t.Helper()

	open, inspect := empty(t)

	openWith(t, open, events(), records())
	checkRecord(t, inspect, recordsTime, eventsTime)
	execute(t, inspect, countRecords)
	execute(t, inspect, countEvents)

	const count = "SELECT count(*) FROM goose_db_version"

	// A second run of any migration would fail: none tolerates its own work.
	before := countIn(t, inspect, count)
	openWith(t, open, records(), events())

	if after := countIn(t, inspect, count); after != before {
		t.Errorf("a start with nothing to do made %d rows into %d", before, after)
	}
}

func checkLate(t *testing.T, empty Empty) {
	t.Helper()

	open, inspect := empty(t)

	openWith(t, open, records(), events())
	checkAbsent(t, inspect, countNotes)

	openWith(t, open, records(), notes(), events())
	// The rows are in the order in which the files ran.
	checkRecord(t, inspect, recordsTime, eventsTime, lateTime)
	execute(t, inspect, countNotes)
}

func checkFailed(t *testing.T, empty Empty) {
	t.Helper()

	open, inspect := empty(t)

	// The first statement works, and the second one has a mistake.
	const table = "CREATE TABLE blocked (id integer);\n"

	blocked := table + "CREATE TABEL others (id integer);"
	mended := table + "CREATE TABLE others (id integer);"

	_, err := open(records(), Set(eventsTime, "create_blocked", blocked, blocked))
	if err == nil || !mistake.MatchString(err.Error()) {
		t.Fatalf("got %v, want an error like %s", err, mistake)
	}

	// The files before it stay applied, and nothing of the failed one does.
	checkRecord(t, inspect, recordsTime)
	execute(t, inspect, noDeployment)
	execute(t, inspect, countRecords)
	checkAbsent(t, inspect, "SELECT 1 FROM blocked")

	openWith(t, open, records(), Set(eventsTime, "create_blocked", mended, mended))
	checkRecord(t, inspect, recordsTime, eventsTime)
	execute(t, inspect, "SELECT 1 FROM others")
}

func checkNewer(t *testing.T, empty Empty) {
	t.Helper()

	open, inspect := empty(t)

	openWith(t, open, records(), events())

	// The second program also has a file that the database lacks.
	for _, sets := range [][]fs.FS{{records()}, {records(), notes()}} {
		_, err := open(sets...)
		if !errors.Is(err, database.ErrTooNew) {
			t.Errorf("without a file that the database has: %v, want %v", err, database.ErrTooNew)
		}
	}

	checkRecord(t, inspect, recordsTime, eventsTime)
	checkAbsent(t, inspect, countNotes)
}

func checkRefused(t *testing.T, empty Empty) {
	t.Helper()

	const create = "CREATE TABLE others (id integer);"

	const badName = "isn't YYYYMMDDHHMMSS_name.sql"

	const month13 int64 = 20991301000000

	open, inspect := empty(t)

	for want, sets := range map[string][]fs.FS{
		"20990101000001_create_records.sql and 20990101000001_create_others.sql have one time": {
			records(), Set(recordsTime, "create_others", create, create),
		},
		"20991301000000_create_others.sql " + badName: {
			Set(month13, "create_others", create, create),
		},
		"0002_create_others.up.sql " + badName: {fstest.MapFS{
			"sqlite/0002_create_others.up.sql":     mapFile(create),
			"postgresql/0002_create_others.up.sql": mapFile(create),
		}},
		"a set has no files": {fstest.MapFS{"20990101000001_create_others.sql": mapFile(create)}},
	} {
		_, err := open(sets...)

		refused := errors.Is(err, database.ErrMigration)
		if err == nil || !refused || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want a refusal with %q", err, want)
		}
	}

	checkAbsent(t, inspect, noRecord, noDeployment)
}

// countIn returns what a query that counts rows finds.
func countIn(t *testing.T, inspect *sql.DB, query string) int {
	t.Helper()

	var rows int

	must(t, inspect.QueryRowContext(t.Context(), query).Scan(&rows))

	return rows
}

// checkRecord expects the rows of the modules' files, in the order in which they
// ran.
func checkRecord(t *testing.T, inspect *sql.DB, want ...int64) {
	t.Helper()

	const query = `SELECT version_id FROM goose_db_version
		WHERE version_id >= 20990000000000 ORDER BY id`

	rows, err := inspect.QueryContext(t.Context(), query)
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	var got []int64

	for rows.Next() {
		var version int64

		must(t, rows.Scan(&version))

		got = append(got, version)
	}

	must(t, rows.Err())

	if !slices.Equal(got, want) {
		t.Fatalf("recorded %d, want %d", got, want)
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
