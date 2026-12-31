// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"runtime"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/pki"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/store"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

// twice opens one database twice, as two servers would.
func twice(tb testing.TB, open func() (*database.DB, error)) (*database.DB, *database.DB) {
	tb.Helper()

	var pools [2]*database.DB

	for index := range pools {
		opened, err := open()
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

func TestSQLite(t *testing.T) {
	t.Parallel()

	storetest.Run(t, func(tb testing.TB) (*database.DB, *database.DB) {
		tb.Helper()

		// Nothing here has to survive a failure of the machine.
		path := sqlitetest.FastPath(tb)

		return twice(tb, func() (*database.DB, error) {
			return sqlite.Open(tb.Context(), path, store.Migrations())
		})
	}, pki.PKI{})
}

func TestPostgreSQL(t *testing.T) {
	t.Parallel()

	storetest.Run(t, func(tb testing.TB) (*database.DB, *database.DB) {
		tb.Helper()

		address := pgtest.Address(tb)

		return twice(tb, func() (*database.DB, error) {
			return postgres.Open(tb.Context(), address, store.Migrations())
		})
	}, pki.PKI{})
}

// Temporary: a failure is the only way to see each case's time in CI's Windows job.
func TestShowTimes(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Error("temporary: show the times")
	}
}
