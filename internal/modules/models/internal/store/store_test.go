// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/models/internal/store"
	"go.tbhb.dev/afakt/internal/modules/models/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

type opener func(context.Context, string, ...fs.FS) (*database.DB, error)

// openStore opens the database at address, and closes it at the test's end.
func openStore(t *testing.T, open opener, address string) store.Store {
	t.Helper()

	opened, err := open(t.Context(), address, store.Migrations())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		err := opened.Close()
		if err != nil {
			t.Error(err)
		}
	})

	return store.New(opened.For("models"))
}

func TestSQLite(t *testing.T) {
	t.Parallel()

	path := sqlitetest.Path(t)

	storetest.LLMProfiles(t,
		openStore(t, sqlite.Open, path), openStore(t, sqlite.Open, path))
}

func TestSQLiteLocked(t *testing.T) {
	t.Parallel()

	path := sqlitetest.Path(t)
	openStore(t, sqlite.Open, path)
	impatient := openStore(t, sqlite.Open, path+"?_pragma=busy_timeout(100)")

	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = other.Close() })

	locked, err := other.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = locked.Close() })

	_, err = locked.ExecContext(t.Context(), "BEGIN EXCLUSIVE")
	if err != nil {
		t.Fatal(err)
	}

	storetest.LockedProfile(t, impatient)
}

func TestPostgreSQL(t *testing.T) {
	t.Parallel()

	address := pgtest.Address(t)

	storetest.LLMProfiles(t,
		openStore(t, postgres.Open, address), openStore(t, postgres.Open, address))
}
