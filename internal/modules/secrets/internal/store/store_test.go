// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/store"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

// fixture creates an empty database. It returns how to open it as a server does, and a
// second connection to it.
type fixture func(t *testing.T) (open func() storetest.Server, inspect *sql.DB)

type opener func(context.Context, string, ...fs.FS) (*database.DB, error)

// server is how to open the database at address, and closes it at the test's end.
func server(t *testing.T, open opener, address string) func() storetest.Server {
	t.Helper()

	return func() storetest.Server {
		t.Helper()

		opened, err := open(t.Context(), address, store.Migrations())
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = opened.Close() }) // A test can have closed it.

		return storetest.Server{
			Store:        store.New(opened.For("secrets")),
			DeploymentID: opened.DeploymentID,
			Close:        opened.Close,
		}
	}
}

func onSQLite(t *testing.T) (func() storetest.Server, *sql.DB) {
	t.Helper()

	path := sqlitetest.Path(t)
	open := server(t, sqlite.Open, path)
	open() // The second connection finds the tables.

	return open, databasetest.OpenSQL(t, "sqlite", path+"?_pragma=busy_timeout(5000)")
}

func onPostgreSQL(t *testing.T) (func() storetest.Server, *sql.DB) {
	t.Helper()

	address := pgtest.Address(t)
	open := server(t, postgres.Open, address)
	open()

	return open, databasetest.OpenSQL(t, "pgx", address)
}

// contracts runs each contract of the store on a database of its own.
func contracts(t *testing.T, empty fixture) {
	t.Helper()

	for name, check := range map[string]func(*testing.T, func() storetest.Server, *sql.DB){
		"secrets": func(t *testing.T, open func() storetest.Server, inspect *sql.DB) {
			t.Helper()
			storetest.Secrets(t, open().Store, open().Store, inspect)
		},
		"properties": func(t *testing.T, open func() storetest.Server, inspect *sql.DB) {
			t.Helper()
			storetest.Properties(t, open().Store, open().Store, inspect)
		},
		"secret values": func(t *testing.T, open func() storetest.Server, inspect *sql.DB) {
			t.Helper()
			storetest.SecretValues(t, open().Store, inspect)
		},
		"key secrets": func(t *testing.T, open func() storetest.Server, _ *sql.DB) {
			t.Helper()
			storetest.KeySecrets(t, open)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			open, inspect := empty(t)
			check(t, open, inspect)
		})
	}
}

func TestSQLite(t *testing.T) {
	t.Parallel()

	contracts(t, onSQLite)
}

func TestPostgreSQL(t *testing.T) {
	t.Parallel()

	contracts(t, onPostgreSQL)
}

// A store whose database is gone says so, and reports no secret as missing.
func TestClosedDatabase(t *testing.T) {
	t.Parallel()

	open, _ := onSQLite(t)
	closed := open()

	err := closed.Close()
	if err != nil {
		t.Fatal(err)
	}

	_, listErr := closed.Store.ListSecrets(t.Context())
	_, idsErr := closed.Store.SecretValueIDs(t.Context())
	_, _, readErr := closed.Store.ReadSecretValue(t.Context(), "gone")

	for _, err := range []error{
		listErr, idsErr, readErr,
		closed.Store.DeleteSecretValue(t.Context(), "gone"),
		closed.Store.InsertSecretValue(t.Context(), "key", "id", []byte("sealed")),
		closed.Store.CheckSecretValueWrite(t.Context()),
	} {
		if err == nil || errors.Is(err, secrets.ErrSecretNotFound) {
			t.Errorf("a closed database: %v", err)
		}
	}
}
