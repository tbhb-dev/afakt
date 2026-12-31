// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io/fs"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/store/storetest"
	platform "go.tbhb.dev/afakt/internal/platform/database"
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

	return database("sqlite", path, sqlite.Open)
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

func TestJoinsPostgres(t *testing.T) {
	t.Parallel()

	storetest.Joins(t, postgresDatabase(t), lastingKey)
}

func postgresDatabase(t *testing.T) storetest.Database {
	t.Helper()

	path := pgtest.Address(t) + " synchronous_commit=off"

	return database("pgx", path, postgres.Open)
}

// database opens servers on the database at path with open.
func database(
	driver, path string,
	open func(context.Context, string, ...fs.FS) (*platform.DB, error),
) storetest.Database {
	openSet := func(t *testing.T, set fs.FS) *storetest.Server {
		t.Helper()

		opened, err := open(t.Context(), path, set)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = opened.Close() })

		return storetest.NewServer(opened)
	}

	return storetest.Database{
		Driver: driver, Path: path, OpenSet: openSet,
		Open: func(t *testing.T) *storetest.Server {
			t.Helper()

			return openSet(t, store.Migrations())
		},
	}
}
