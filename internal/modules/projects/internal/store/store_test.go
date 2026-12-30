// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/projects/internal/store"
	"go.tbhb.dev/afakt/internal/modules/projects/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

// twice opens one database twice, as two servers would.
func twice(
	tb testing.TB, open storetest.OpenAt, address string,
) (*database.DB, *database.DB) {
	tb.Helper()

	var pools [2]*database.DB

	for index := range pools {
		opened, err := open(tb.Context(), address)
		if err != nil {
			tb.Fatal(err)
		}

		tb.Cleanup(func() {
			err := opened.Close()
			if err != nil {
				tb.Error(err)
			}
		})

		pools[index] = opened
	}

	return pools[0], pools[1]
}

func openSQLite(ctx context.Context, path string) (*database.DB, error) {
	return sqlite.Open(ctx, path, events.Migrations(), store.Migrations())
}

func openPostgreSQL(ctx context.Context, address string) (*database.DB, error) {
	return postgres.Open(ctx, address, events.Migrations(), store.Migrations())
}

func TestSQLite(t *testing.T) {
	t.Parallel()

	storetest.Run(t, false, func(tb testing.TB) (*database.DB, *database.DB) {
		tb.Helper()

		return twice(tb, openSQLite, sqlitetest.Path(tb))
	})
}

// The default level of these pools' transactions is the strictest one, which the store
// doesn't take for its writes.
func TestPostgreSQL(t *testing.T) {
	t.Parallel()

	const strictest = " synchronous_commit=off default_transaction_isolation=serializable"

	storetest.Run(t, true, func(tb testing.TB) (*database.DB, *database.DB) {
		tb.Helper()

		return twice(tb, openPostgreSQL, pgtest.Address(tb)+strictest)
	})
}

func TestProjectWriter(t *testing.T) {
	t.Parallel()

	// The child gets the address of one database, so its form says which it is.
	storetest.Hold(t, func(ctx context.Context, address string) (*database.DB, error) {
		if address[0] == '/' {
			return openSQLite(ctx, address)
		}

		return openPostgreSQL(ctx, address)
	})
}

// The path has no option, so the store has the server's settings for durability.
func TestSQLiteProjectSurvives(t *testing.T) {
	t.Parallel()

	storetest.Survives(t, openSQLite, sqlitetest.Path(t))
}

func TestPostgreSQLProjectSurvives(t *testing.T) {
	t.Parallel()

	storetest.Survives(t, openPostgreSQL, pgtest.Address(t))
}
