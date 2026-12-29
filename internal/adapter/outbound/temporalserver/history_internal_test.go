// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"database/sql"
	"log/slog"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Safety: the port stays from one start to the next. If another program has it, the
// server says that workers have to restart, and keeps the new one.
func TestFrontendPort(t *testing.T) {
	t.Parallel()

	var logs strings.Builder

	folder, log := t.TempDir(), slog.New(slog.NewTextHandler(&logs, nil))
	choose := func() int {
		port, err := frontendPort(t.Context(), folder, log)
		if err != nil {
			t.Fatal(err)
		}

		return port
	}

	first := choose()
	if again := choose(); again != first || logs.Len() > 0 {
		t.Fatalf("got %d after %d\n%s", again, first, &logs)
	}

	if first >= 32768 { // Linux gives out ports from here on, macOS and Windows from 49152.
		t.Errorf("an outgoing connection can have the port %d", first)
	}

	taken := net.JoinHostPort(loopback, strconv.Itoa(first))

	other, err := new(net.ListenConfig).Listen(t.Context(), "tcp", taken)
	if err != nil || other == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	defer func() { _ = other.Close() }()

	second, third := choose(), choose()

	if second == first || third != second ||
		!strings.Contains(logs.String(), "Restart the workers") {
		t.Errorf("got %d and %d with the port %d taken\n%s", second, third, first, &logs)
	}
}

// Safety: a setup of the schema that fails in the middle adds no table, so that the next
// start sets up the whole schema.
func TestSetUpSchemaIsWhole(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), historyFile)

	database, err := sql.Open("sqlite", path)
	if err != nil || database == nil {
		panic(err) // The analyzer needs a terminating path.
	}

	defer func() { _ = database.Close() }()

	// Temporal makes this one last.
	_, err = database.ExecContext(t.Context(), "CREATE TABLE executions_visibility (x)")
	if err != nil {
		t.Fatal(err)
	}

	failed := setUpSchema(t.Context(), path)

	var tables int

	err = database.QueryRowContext(t.Context(),
		"SELECT count(*) FROM sqlite_schema WHERE type = 'table'").Scan(&tables)
	if failed == nil || err != nil || tables != 1 {
		t.Errorf("the setup gave %v and left %d tables, %v", failed, tables, err)
	}
}
