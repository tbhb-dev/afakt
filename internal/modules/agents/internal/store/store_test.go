// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"io/fs"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/store"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/store/storetest"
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

	return store.New(opened.For("agents"))
}

func TestSQLite(t *testing.T) {
	t.Parallel()

	path := sqlitetest.Path(t)

	storetest.Launches(t, openStore(t, sqlite.Open, path), openStore(t, sqlite.Open, path))
}

func TestPostgreSQL(t *testing.T) {
	t.Parallel()

	address := pgtest.Address(t)

	storetest.Launches(t,
		openStore(t, postgres.Open, address), openStore(t, postgres.Open, address))
}
