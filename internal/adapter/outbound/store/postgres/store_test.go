// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package postgres_test

import (
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

func TestStore(t *testing.T) {
	t.Parallel()

	dsn := os.Getenv("AFAKT_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("set AFAKT_TEST_POSTGRES to a keyword connection string")
	}
	// Sequential calls reuse one connection. Its temporary schema disappears on close.
	store, err := postgres.Open(t.Context(), dsn+" search_path=pg_temp")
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
}
