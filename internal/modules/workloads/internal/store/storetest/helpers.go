// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// The projects of these checks. Another module has their records.
const (
	defaultProject = "project_01kc000000e008000000000001"
	otherProject   = "project_01kc000000e008000000000002"
)

type actions = map[string]func(*rapid.T)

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

func checkRefusal(t *testing.T, err error, want string) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want an error about %q", err, want)
	}
}

func wantError(t *testing.T, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// expect compares errors.
func expect(run *rapid.T, call string, got, want error) {
	expectSame(run, call, errors.Is(got, want), got, want)
}

// expectSame fails with a message that stays the same, because rapid shrinks a case
// only while it does. What varies goes to the log.
func expectSame(run *rapid.T, call string, same bool, got, want any) {
	if !same {
		run.Logf("%s: got %+v, want %+v", call, got, want)
		run.Fatalf("%s: wrong answer", call)
	}
}
