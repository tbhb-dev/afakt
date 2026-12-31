// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"io/fs"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/audit/internal/store"
	"go.tbhb.dev/afakt/internal/modules/audit/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

func TestSQLite(t *testing.T) {
	t.Parallel()

	storetest.Run(t, false, func(tb testing.TB, callers fs.FS) *database.DB {
		tb.Helper()

		return sqlitetest.Open(tb, store.Migrations(), callers)
	})
}

// A role that doesn't wait for the disk is what the log has to overrule for a record
// that must be durable before the call returns.
func TestPostgreSQL(t *testing.T) {
	t.Parallel()

	storetest.Run(t, true, func(tb testing.TB, callers fs.FS) *database.DB {
		tb.Helper()

		address := pgtest.Address(tb) + " synchronous_commit=off"

		opened, err := postgres.Open(tb.Context(), address, store.Migrations(), callers)
		if err != nil {
			tb.Fatal(err)
		}

		tb.Cleanup(func() {
			err := opened.Close()
			if err != nil {
				tb.Error(err)
			}
		})

		return opened
	})
}
