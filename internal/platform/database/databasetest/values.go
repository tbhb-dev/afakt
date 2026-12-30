// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package databasetest

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

var errNoRecord = errors.New("no such record")

// Values checks what a handle does for the SQL of both databases. postgres says
// which one the database is.
func Values(t *testing.T, empty Empty, postgres bool) {
	t.Helper()

	db, _ := opened(t, empty, records())
	handle := db.For("mine")

	querier, err := handle.Querier(t.Context())
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	checkIDs(t, handle, postgres)
	checkTimes(t, handle, querier)
	checkRepeats(t, handle, querier, postgres)
}

func checkIDs(t *testing.T, handle *database.Handle, postgres bool) {
	t.Helper()

	if handle.Postgres() != postgres {
		t.Errorf("Postgres() = %t, want %t", handle.Postgres(), postgres)
	}

	identifier := typeid.New("project", time.Now(), [10]byte{1})

	kept, err := handle.ID("project", identifier)
	must(t, err)

	if want := postgres; strings.Contains(kept, "-") != want {
		t.Errorf("the database keeps %s", kept)
	}

	public, err := handle.PublicID("project", kept)
	must(t, err)

	if public != identifier {
		t.Errorf("PublicID = %s, want %s", public, identifier)
	}

	empty, err := handle.OptionalID("project", "")
	must(t, err)

	given, err := handle.OptionalID("project", identifier)
	must(t, err)

	if empty.Valid || given != database.Optional(kept) {
		t.Errorf("OptionalID = %v and %v", empty, given)
	}
}

func checkTimes(t *testing.T, handle *database.Handle, querier database.Querier) {
	t.Helper()

	ctx := t.Context()
	instant := time.Date(2026, 1, 2, 3, 4, 5, 6000, time.UTC)

	const insert = "INSERT INTO records (id, name, changed_at) VALUES ($1, $1, $2) RETURNING id"

	for name, want := range map[string]time.Time{"some": instant, "none": {}} {
		row := querier.QueryRowContext(ctx, insert, name, handle.TimeValue(want))
		must(t, database.WriteOne(row, sql.ErrNoRows))

		var got database.Time

		const query = "SELECT changed_at FROM records WHERE id = $1"

		must(t, querier.QueryRowContext(ctx, query+handle.ForUpdate(), name).Scan(&got))

		if !got.Equal(want) {
			t.Errorf("%s: read %s, want %s", name, got, want)
		}
	}

	var now database.Time

	must(t, querier.QueryRowContext(ctx, "SELECT "+handle.Now()).Scan(&now))

	// SQLite's clock comes as text, without the microseconds of a stored time.
	if time.Since(now.Time).Abs() > time.Minute {
		t.Errorf("Now() read %s", now)
	}
}

func checkRepeats(t *testing.T, handle *database.Handle, querier database.Querier, postgres bool) {
	t.Helper()

	const insert = "INSERT INTO records (id, name) VALUES ($1, $2) RETURNING id"

	add := func(id, name any) error {
		return database.WriteOne(querier.QueryRowContext(t.Context(), insert, id, name), nil)
	}

	must(t, add("a", "first"))

	for _, test := range []struct {
		err        error
		constraint string
		repeated   bool
	}{
		{add("a", "second"), "records_pkey", true},
		{add("b", "first"), "records_name_key", true},
		{add("b", nil), "", false},
		{nil, "", false},
	} {
		if !postgres {
			test.constraint = ""
		}

		constraint, repeated := handle.UniqueViolation(test.err)
		if constraint != test.constraint || repeated != test.repeated {
			t.Errorf("UniqueViolation(%v) = %q, %t", test.err, constraint, repeated)
		}
	}

	const update = "UPDATE records SET name = name WHERE id = 'nobody' RETURNING id"

	err := database.WriteOne(querier.QueryRowContext(t.Context(), update), errNoRecord)
	if !errors.Is(err, errNoRecord) {
		t.Errorf("a write of nothing: %v", err)
	}
}
