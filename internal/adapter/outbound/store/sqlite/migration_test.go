// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite_test

import (
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

// Migration 26 creates the table of starts again. Every table that refers to
// starts still does afterward, and no row refers to anything that's gone.
func TestStartReferencesStay(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "afakt.db")
	database := storetest.OpenSQL(t, "sqlite", path)

	const before = 25

	storetest.MigrateTo(t, sqlite.Migrations(), before, database)
	openStore(t, path)

	const referrers = `SELECT group_concat(m.name, ' ' ORDER BY m.name) FROM sqlite_master m
		JOIN pragma_foreign_key_list(m.name) f ON f."table"='workload_starts' AND f.seq=0`

	var tables string

	err := database.QueryRowContext(t.Context(), referrers).Scan(&tables)
	if err != nil || tables != "workload_content workload_outputs" {
		t.Errorf("got the tables %q, %v", tables, err)
	}

	rows, err := database.QueryContext(t.Context(), "PRAGMA foreign_key_check")
	requireNoError(t, err)

	defer func() { requireNoError(t, rows.Close()) }()

	if rows.Next() {
		t.Error("a row refers to one that doesn't exist")
	}

	requireNoError(t, rows.Err())
}
