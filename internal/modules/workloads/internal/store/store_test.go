// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"runtime"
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

func TestJoinsSQLite(t *testing.T) {
	t.Parallel()

	storetest.Joins(t, sqliteDatabase(t), lastingKey)
}

// lastingKey makes the public half of a new key, as a worker has one.
func lastingKey(t *testing.T) crypto.PublicKey {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return key.Public()
}

func sqliteDatabase(t *testing.T) storetest.Database {
	t.Helper()

	// Nothing here has to survive a failure of the machine.
	path := sqlitetest.FastPath(t)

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

func TestJoinsPostgres(t *testing.T) {
	t.Parallel()

	storetest.Joins(t, postgresDatabase(t), lastingKey)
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

// Temporary: a failure is the only way to see each case's time in CI's Windows job.
func TestShowTimes(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Error("temporary: show the times")
	}
}
