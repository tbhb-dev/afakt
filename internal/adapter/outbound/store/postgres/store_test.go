// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

func TestStore(t *testing.T) {
	t.Parallel()

	dsn := os.Getenv("AFAKT_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("set AFAKT_TEST_POSTGRES to a keyword connection string")
	}
	// An isolated schema lets the writers use independent connections.
	admin := storetest.OpenSQL(t, "pgx", dsn)

	schema := fmt.Sprintf("store_%d", time.Now().UnixNano())

	_, err := admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, err := admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		if err != nil {
			t.Error(err)
		}
	})

	path := dsn + " search_path=" + schema

	store, err := postgres.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		err := store.Close()
		if err != nil {
			t.Error(err)
		}
	})
	storetest.Run(t, store)
	storetest.Agents(t, store)

	database := storetest.OpenSQL(t, "pgx", path)

	storetest.Workloads(t, store, store, database, true)
	storetest.Outbox(t, store, store, database, true)

	// Every migration runs again on a database that has rows.
	again, err := postgres.Open(t.Context(), path)
	if err != nil || again.Close() != nil {
		t.Fatal("reopen:", err)
	}
}
