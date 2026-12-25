// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/domain/port"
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
	storetest.LLMProfiles(t, store, openStore(t, path))

	other := openStore(t, filepath.Join(t.TempDir(), "other.db"))
	storetest.Deployment(t, store, openStore(t, path), other, database)
	storetest.Connected(t, store)
}

func TestProperties(t *testing.T) {
	t.Parallel()

	path := filepath.Join(
		t.TempDir(),
		"store.db",
	) + "?_pragma=busy_timeout(5000)&_pragma=synchronous(0)"
	database := storetest.OpenSQL(t, "sqlite", path)
	storetest.Properties(t, openStore(t, path), openStore(t, path), database, false)
}

//nolint:ireturn // The contract takes the port.
func lockServer(_ context.Context, path string) (port.ServerLock, error) {
	return sqlite.LockServer(path) //nolint:wrapcheck // The contract looks at the error.
}

func TestServerLockHolder(t *testing.T) {
	t.Parallel()

	storetest.HoldServerLock(t, lockServer)
}

func TestServerLock(t *testing.T) {
	t.Parallel()

	storetest.ServerLock(t, lockServer, filepath.Join(t.TempDir(), "store.db"))
}

func TestServerLockSymlink(t *testing.T) {
	t.Parallel()

	realDir := filepath.Join(t.TempDir(), "real")
	dirLink := filepath.Join(t.TempDir(), "dir-link")
	fileLink := filepath.Join(t.TempDir(), "file-link.db")
	dbPath := filepath.Join(realDir, "store.db")

	for _, err := range []error{
		os.Mkdir(realDir, 0o700),
		os.Symlink(realDir, dirLink),
		os.Symlink(dbPath, fileLink),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	first, err := sqlite.LockServer(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = first.Release() })

	for _, alias := range []string{fileLink, filepath.Join(dirLink, "store.db")} {
		_, err = sqlite.LockServer(alias)
		if !errors.Is(err, port.ErrServerRunning) {
			t.Errorf("LockServer(%s) = %v, want ErrServerRunning", alias, err)
		}
	}

	err = os.WriteFile(dbPath, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = sqlite.LockServer(fileLink)
	if !errors.Is(err, port.ErrServerRunning) {
		t.Errorf("LockServer(existing symlink) = %v, want ErrServerRunning", err)
	}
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
