// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

func TestSQLite(t *testing.T) {
	t.Parallel()

	storetest.Contract(t, sqliteDatabase(t))
}

func TestSchedulingSQLite(t *testing.T) {
	t.Parallel()

	storetest.Scheduling(t, sqliteDatabase(t))
}

func TestInstanceRequestsSQLite(t *testing.T) {
	t.Parallel()

	storetest.InstanceRequests(t, sqliteDatabase(t))
}

func sqliteDatabase(t *testing.T) storetest.Database {
	t.Helper()

	// Nothing here has to survive a failure of the machine.
	path := sqlitetest.Path(t) + "?_pragma=busy_timeout(5000)&_synchronous=off"

	return storetest.Database{
		Driver: "sqlite", Path: path,
		Open: func(t *testing.T) *storetest.Server {
			t.Helper()

			opened, err := sqlite.Open(t.Context(), path, store.Migrations())
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _ = opened.Close() })

			return storetest.NewServer(opened)
		},
	}
}

func TestPostgres(t *testing.T) {
	t.Parallel()

	storetest.Contract(t, postgresDatabase(t))
}

func TestSchedulingPostgres(t *testing.T) {
	t.Parallel()

	storetest.Scheduling(t, postgresDatabase(t))
}

func TestInstanceRequestsPostgres(t *testing.T) {
	t.Parallel()

	storetest.InstanceRequests(t, postgresDatabase(t))
}

func postgresDatabase(t *testing.T) storetest.Database {
	t.Helper()

	path := pgtest.Address(t) + " synchronous_commit=off"

	return storetest.Database{
		Driver: "pgx", Path: path,
		Open: func(t *testing.T) *storetest.Server {
			t.Helper()

			opened, err := postgres.Open(t.Context(), path, store.Migrations())
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _ = opened.Close() })

			return storetest.NewServer(opened)
		},
	}
}
