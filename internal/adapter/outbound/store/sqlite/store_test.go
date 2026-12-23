// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite_test

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

func TestStore(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db") + "?_pragma=busy_timeout(5000)"
	store := openStore(t, path)
	database := storetest.OpenSQL(t, "sqlite", path+"&_pragma=foreign_keys(1)")

	storetest.Workloads(t, store, openStore(t, path), database, false)
	storetest.Outbox(t, store, openStore(t, path), database, false)
	storetest.SecretAudit(t, store, database)
	storetest.Secrets(t, store, openStore(t, path), database)
}

func openStore(t *testing.T, path string) sqlite.Store {
	t.Helper()

	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		err := store.Close()
		if err != nil {
			t.Error(err)
		}
	})

	return store
}

func TestMigrations(t *testing.T) {
	t.Parallel()

	storetest.Migrations(t, func(t *testing.T) (func() error, *sql.DB) {
		t.Helper()

		path := filepath.Join(t.TempDir(), "afakt.db")
		open := func() error {
			store, err := sqlite.Open(t.Context(), path)
			if err != nil {
				return fmt.Errorf("open: %w", err)
			}

			return errors.Join(store.Close())
		}

		return open, storetest.OpenSQL(t, "sqlite", path)
	})
}
