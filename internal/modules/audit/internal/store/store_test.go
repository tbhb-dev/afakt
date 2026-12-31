// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/audit/internal/store"
	"go.tbhb.dev/afakt/internal/modules/audit/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

func TestSQLite(t *testing.T) {
	t.Parallel()

	storetest.Run(t, false, func(tb testing.TB, callers fs.FS) *database.DB {
		tb.Helper()

		return sqlitetest.Open(tb, store.Migrations(), callers)
	})
}

// A role that doesn't wait for the disk is what the log has to overrule for a record
// that must be durable before the call returns.
func TestPostgreSQL(t *testing.T) {
	t.Parallel()

	storetest.Run(t, true, func(tb testing.TB, callers fs.FS) *database.DB {
		tb.Helper()

		address := pgtest.Address(tb) + " synchronous_commit=off"

		opened, err := postgres.Open(tb.Context(), address, store.Migrations(), callers)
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
	})
}

// onlyFirst is the module's set without the migrations after the one that made the log.
func onlyFirst(t *testing.T) fs.FS {
	t.Helper()

	files := fstest.MapFS{}

	err := fs.WalkDir(store.Migrations(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.Contains(name, "_create_") {
			return err
		}

		data, err := fs.ReadFile(store.Migrations(), name)

		var file fstest.MapFile

		file.Data = data
		files[name] = &file

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

// A database with records keeps them when the log gets its new columns.
func TestRecordsSurviveTheNewColumns(t *testing.T) {
	t.Parallel()

	path := sqlitetest.Path(t)

	before, err := sqlite.Open(t.Context(), path, onlyFirst(t))
	if err != nil || before == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	querier, err := before.For("audit").Querier(t.Context())
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	_, err = querier.ExecContext(t.Context(), `INSERT INTO audit_events
		(action, kind, secret_id, version, actor)
		VALUES ('secrets.create', 'act', 'secret_01kd2y8m3zf5s9q7v4x6n0t1ab', 1, 'uid:501')`)
	if err != nil {
		t.Fatal(err)
	}

	err = before.Close()
	if err != nil {
		t.Fatal(err)
	}

	after, err := sqlite.Open(t.Context(), path, store.Migrations())
	if err != nil || after == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	t.Cleanup(func() { _ = after.Close() })

	var query audit.Query

	entries, err := store.New(after.For("audit")).Read(t.Context(), query)
	if err != nil || len(entries) != 1 || entries[0].Actor != "uid:501" ||
		entries[0].Version != 1 || entries[0].SecretID == "" || entries[0].WorkerID != "" {
		t.Errorf("after the new columns: %+v, %v", entries, err)
	}
}
