// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"io/fs"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
	platform "go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

func TestSQLite(t *testing.T) {
	t.Parallel()

	storetest.Contract(t, sqliteDatabase(t))
}

func TestSchedulingSQLite(t *testing.T) {
	t.Parallel()

	storetest.Scheduling(t, sqliteDatabase(t))
}

func sqliteDatabase(t *testing.T) storetest.Database {
	t.Helper()

	// Nothing here has to survive a failure of the machine. With the journal in
	// memory, a commit doesn't create and delete a file, which is slow on Windows.
	path := sqlitetest.Path(t) +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(memory)&_synchronous=off"

	return database("sqlite", path, sqlite.Open)
}

func TestPostgres(t *testing.T) {
	t.Parallel()

	storetest.Contract(t, postgresDatabase(t))
}

func TestSchedulingPostgres(t *testing.T) {
	t.Parallel()

	storetest.Scheduling(t, postgresDatabase(t))
}

func postgresDatabase(t *testing.T) storetest.Database {
	t.Helper()

	path := pgtest.Address(t) + " synchronous_commit=off"

	return database("pgx", path, postgres.Open)
}

// database opens servers on the database at path with open.
func database(
	driver, path string,
	open func(context.Context, string, ...fs.FS) (*platform.DB, error),
) storetest.Database {
	openSet := func(t *testing.T, set fs.FS) *storetest.Server {
		t.Helper()

		opened, err := open(t.Context(), path, set)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = opened.Close() })

		return storetest.NewServer(opened)
	}

	return storetest.Database{
		Driver: driver, Path: path, OpenSet: openSet,
		Open: func(t *testing.T) *storetest.Server {
			t.Helper()

			return openSet(t, store.Migrations())
		},
	}
}
