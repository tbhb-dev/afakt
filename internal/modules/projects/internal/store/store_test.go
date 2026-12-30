// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/projects/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

type fixture func(t *testing.T) (*database.Handle, store.Store, *sql.DB)

type opener func(context.Context, string, ...fs.FS) (*database.DB, error)

func openStore(t *testing.T, open opener, address string) (*database.Handle, store.Store) {
	t.Helper()

	opened, err := open(t.Context(), address, store.Migrations())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = opened.Close() })

	handle := opened.For("projects")

	return handle, store.New(handle)
}

func onSQLite(t *testing.T) (*database.Handle, store.Store, *sql.DB) {
	t.Helper()

	path := sqlitetest.Path(t)
	handle, projectStore := openStore(t, sqlite.Open, path)

	return handle, projectStore, databasetest.OpenSQL(
		t,
		"sqlite",
		path+"?_pragma=busy_timeout(5000)",
	)
}

func onPostgreSQL(t *testing.T) (*database.Handle, store.Store, *sql.DB) {
	t.Helper()

	address := pgtest.Address(t)
	handle, projectStore := openStore(t, postgres.Open, address)

	return handle, projectStore, databasetest.OpenSQL(t, "pgx", address)
}

func checkEnsureDefault(t *testing.T, setup fixture) {
	t.Helper()

	handle, projectStore, inspect := setup(t)

	err := projectStore.EnsureDefault(t.Context())
	if err != nil {
		t.Fatalf("first EnsureDefault: %v", err)
	}

	err = projectStore.EnsureDefault(t.Context())
	if err != nil {
		t.Fatalf("second EnsureDefault: %v", err)
	}

	var count int

	err = inspect.QueryRowContext(t.Context(), `SELECT count(*) FROM projects`).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf("project count = %d, want 1", count)
	}

	var projectID, name string

	err = inspect.QueryRowContext(t.Context(), `SELECT id, name FROM projects`).
		Scan(&projectID, &name)
	if err != nil {
		t.Fatal(err)
	}

	gotID, err := handle.PublicID("project", projectID)
	if err != nil {
		t.Fatal(err)
	}

	if gotID != projects.DefaultID || name != "default" {
		t.Errorf("got (%q, %q), want (%q, %q)", gotID, name, projects.DefaultID, "default")
	}
}

func checkNameConstraint(t *testing.T, setup fixture) {
	t.Helper()

	handle, _, inspect := setup(t)

	key, err := handle.ID("project", projects.DefaultID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = inspect.ExecContext(
		t.Context(),
		`INSERT INTO projects (id, name) VALUES ($1, $2)`,
		key, "Bad_Name",
	)
	if err == nil {
		t.Error("invalid project name was accepted")
	}
}

func checkProjectsStore(t *testing.T, setup fixture) {
	t.Helper()

	t.Run("ensure default is idempotent", func(t *testing.T) {
		t.Parallel()
		checkEnsureDefault(t, setup)
	})

	t.Run("name check rejects invalid names", func(t *testing.T) {
		t.Parallel()
		checkNameConstraint(t, setup)
	})
}

func TestSQLite(t *testing.T) {
	t.Parallel()

	checkProjectsStore(t, onSQLite)
}

func TestPostgreSQL(t *testing.T) {
	t.Parallel()

	checkProjectsStore(t, onPostgreSQL)
}
