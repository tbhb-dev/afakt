// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/projects/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/events"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const defaultProjectName = "default"

func TestNewValidation(t *testing.T) {
	t.Parallel()

	_, err := afaktserver.New(nil)
	if err == nil {
		t.Error("New with nil db succeeded")
	}
}

func TestProject(t *testing.T) {
	t.Parallel()

	mod := openProjectModule(t)
	if mod == nil {
		t.Fatal("project module did not open")

		return
	}

	ctx := t.Context()

	err := mod.EnsureDefault(ctx)
	if err != nil {
		t.Fatal(err)
	}

	for _, ref := range []string{defaultProjectName, projects.DefaultID} {
		got, err := mod.Project(ctx, ref)
		if err != nil || got.ID != projects.DefaultID || got.Name != defaultProjectName ||
			got.Revision != 1 {
			t.Errorf("Project(%q) = %+v, %v, want the default project", ref, got, err)
		}
	}

	for _, ref := range []string{"missing", strings.TrimPrefix(projects.DefaultID, "project_")} {
		_, err := mod.Project(ctx, ref)
		if !errors.Is(err, projects.ErrNotFound) {
			t.Errorf("Project(%q) returned %v, want %v", ref, err, projects.ErrNotFound)
		}
	}
}

func openProjectModule(t *testing.T) *afaktserver.Module {
	t.Helper()

	opened, err := sqlite.Open(
		t.Context(),
		sqlitetest.Path(t),
		events.Migrations(),
		afaktserver.Migrations(),
	)
	if err != nil || opened == nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() {
		err := opened.Close()
		if err != nil {
			t.Error(err)
		}
	})

	mod, err := afaktserver.New(opened.For("projects"))
	if err != nil || mod == nil {
		t.Fatal(err)

		return nil
	}

	return mod
}

func ensureDefaultOnce(t *testing.T, path string) {
	t.Helper()

	opened, err := sqlite.Open(t.Context(), path, events.Migrations(), afaktserver.Migrations())
	if err != nil || opened == nil {
		t.Fatal(err)

		return
	}

	mod, err := afaktserver.New(opened.For("projects"))
	if err != nil || mod == nil {
		_ = opened.Close()

		t.Fatal(err)

		return
	}

	err = mod.EnsureDefault(t.Context())
	if err != nil {
		_ = opened.Close()

		t.Fatalf("EnsureDefault: %v", err)
	}

	err = opened.Close()
	if err != nil {
		t.Fatal(err)
	}
}

func TestEnsureDefaultAcrossRestart(t *testing.T) {
	t.Parallel()

	path := sqlitetest.Path(t)

	for range 2 {
		ensureDefaultOnce(t, path)
	}

	inspect := databasetest.OpenSQL(t, "sqlite", path+"?_pragma=busy_timeout(5000)")

	var (
		count           int
		projectID, name string
	)

	err := inspect.QueryRowContext(t.Context(), `SELECT count(*) FROM projects`).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf("project count = %d, want 1", count)
	}

	err = inspect.QueryRowContext(t.Context(), `SELECT id, name FROM projects`).
		Scan(&projectID, &name)
	if err != nil {
		t.Fatal(err)
	}

	if projectID != projects.DefaultID || name != defaultProjectName {
		t.Errorf(
			"got (%q, %q), want (%q, %q)",
			projectID,
			name,
			projects.DefaultID,
			defaultProjectName,
		)
	}
}
