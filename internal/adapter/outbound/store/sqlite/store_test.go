// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite_test

import (
	"errors"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

func TestStore(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "events.db") + "?_pragma=busy_timeout(5000)"
	store := openStore(t, path)
	storetest.Run(t, store)
	storetest.Agents(t, store)

	database := storetest.OpenSQL(t, "sqlite", path+"&_pragma=foreign_keys(1)")

	storetest.Workloads(t, store, openStore(t, path), database, false)
	storetest.Outbox(t, store, openStore(t, path))
	storetest.Execs(t, store, openStore(t, path))
	storetest.Idempotency(t, store, openStore(t, path))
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

func TestReopen(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "events.db")

	first, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(first.WriteEvent(t.Context(), 1, "hello"), first.Close())
	if err != nil {
		t.Fatal(err)
	}

	got, err := openStore(t, path).ReadEvent(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if got != "hello" {
		t.Fatalf("read after reopen = %q, want hello", got)
	}
}
