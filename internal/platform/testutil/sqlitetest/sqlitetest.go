// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sqlitetest gives each test a database file of its own, in a temporary
// folder.
package sqlitetest

import (
	"io/fs"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/events"
)

// Path names a database file that doesn't exist yet.
func Path(tb testing.TB) string {
	tb.Helper()

	return filepath.Join(tb.TempDir(), "server.db")
}

// FastPath is [Path] with settings that make a commit cheap. SQLite doesn't wait
// for the disk, and keeps its journal in memory instead of creating and deleting a
// file for each commit, which is slow on Windows. A transaction still rolls back,
// and locks as the server's do. The database may not survive the end of its
// process, so a test of that uses [Path].
func FastPath(tb testing.TB) string {
	tb.Helper()

	// A connection that a test opens itself waits for a lock only with busy_timeout.
	return Path(tb) + "?_pragma=busy_timeout(5000)&_synchronous=off&_journal_mode=memory"
}

// Open creates a database at a [FastPath] with the migrations of the outbox, of the
// history of records, and of each set, and closes it at the test's end.
func Open(tb testing.TB, migrations ...fs.FS) *database.DB {
	tb.Helper()

	sets := append([]fs.FS{events.Migrations()}, migrations...)

	opened, err := sqlite.Open(tb.Context(), FastPath(tb), sets...)
	if err != nil {
		tb.Fatal(err)
	}

	tb.Cleanup(func() {
		err := opened.Close()
		if err != nil {
			tb.Error(err)
		}
	})

	return opened
}
