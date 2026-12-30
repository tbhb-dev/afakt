// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package storetest is the contract of the module's store, which SQLite and PostgreSQL
// both have to keep.
package storetest

import (
	"context"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/projects/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// Open opens one new database through two pools, as two servers would, with the
// migrations of the module and of the outbox and the history.
type Open func(t testing.TB) (first, second *database.DB)

// server is one server's store over its pool.
type server struct {
	store  *store.Store
	handle *database.Handle
}

func newServer(db *database.DB) server {
	handle := db.For("projects")

	return server{store: store.New(handle), handle: handle}
}

// world is two servers on one database.
type world struct {
	first, second server
	postgres      bool
}

// defaultName is the name of the default project.
const defaultName = "default"

// Run checks the store on the databases that open makes.
func Run(t *testing.T, postgres bool, open Open) {
	t.Helper()

	for name, check := range map[string]func(*testing.T, world){
		"has the default project once":            checkDefault,
		"refuses a default whose name is taken":   checkDefaultTaken,
		"creates, reads, and lists":               checkCreate,
		"leaves nothing of a refused create":      checkRefusedCreates,
		"renames with history and event":          checkRename,
		"leaves nothing of a refused rename":      checkRefusedRenames,
		"leaves nothing of a change without":      checkRefusedEvents,
		"goes with the module's own transaction":  checkRollback,
		"renames at once":                         checkRenamesAtOnce,
		"keeps its history":                       checkAppendOnly,
		"agrees with a model of creates and more": checkModel,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			first, second := open(t)
			check(t, world{
				first: newServer(first), second: newServer(second), postgres: postgres,
			})
		})
	}
}

func operator() history.Actor { return history.Actor{Kind: history.Operator, ID: ""} }

// stranger is an actor that the history refuses, after the project's row is written.
func stranger() history.Actor { return history.Actor{Kind: "somebody", ID: ""} }

func checkDefault(t *testing.T, env world) {
	t.Helper()

	env.wantRows(t, "0 0 0")
	must(t, env.first.store.EnsureDefaultProject(t.Context()))
	env.wantRows(t, "1 1 1")

	standard := env.read(t, projects.DefaultID)
	if standard.Name != defaultName || standard.Revision != 1 || standard.CreatedAt.IsZero() ||
		env.read(t, defaultName) != standard {
		t.Errorf("the default project: %+v", standard)
	}

	const byServer = `SELECT count(*) FROM record_revisions
		WHERE actor_kind='server' AND actor_id IS NULL`

	if got := env.first.text(t, byServer); got != "1" {
		t.Errorf("revisions by the server: %s, want 1", got)
	}

	// A second run, also many at once, does nothing.
	atOnce(t, env, func(each server) error {
		return each.store.EnsureDefaultProject(t.Context())
	})
	env.wantRows(t, "1 1 1")

	// Its ID makes it the default project, also under another name.
	renamed, err := env.first.store.RenameProject(
		t.Context(), projects.DefaultID, "old", operator(),
	)
	must(t, err)

	_, err = env.first.store.CreateProject(t.Context(), defaultName, operator())
	must(t, err)
	must(t, env.second.store.EnsureDefaultProject(t.Context()))

	if got := env.read(t, projects.DefaultID); got != renamed {
		t.Errorf("the default project: %+v, want %+v", got, renamed)
	}

	env.wantRows(t, "2 3 3")
	env.wantHistory(t)
}

// Many servers can start on a new database together.
func atOnce(t *testing.T, env world, work func(server) error) {
	t.Helper()

	const each = 4

	servers := []server{env.first, env.second}
	failures := make(chan error, len(servers)*each)

	for range each {
		for _, one := range servers {
			go func() { failures <- work(one) }()
		}
	}

	for range cap(failures) {
		must(t, <-failures)
	}
}

func checkDefaultTaken(t *testing.T, env world) {
	t.Helper()

	_, err := env.first.store.CreateProject(t.Context(), defaultName, operator())
	must(t, err)

	wantError(t, env.first.store.EnsureDefaultProject(t.Context()), projects.ErrNameTaken)
	env.wantRows(t, "1 1 1")

	_, err = env.first.store.ReadProject(t.Context(), projects.DefaultID)
	wantError(t, err, projects.ErrNotFound)
}

// The context's transaction is the module's, so a caller of the store can undo it all.
func checkRollback(t *testing.T, env world) {
	t.Helper()

	err := env.first.handle.InTx(t.Context(), func(ctx context.Context) error {
		must(t, env.first.store.EnsureDefaultProject(ctx))

		record, err := env.first.store.CreateProject(ctx, "undone", operator())
		must(t, err)

		_, err = env.first.store.RenameProject(ctx, record.ID, "renamed", operator())
		must(t, err)

		listed, err := env.first.store.ListProjects(ctx)
		must(t, err)

		// The default project, and the one that it renamed.
		if len(listed) != len([]string{defaultName, "renamed"}) {
			t.Errorf("the transaction lists %+v", listed)
		}

		return errWork
	})
	if !errors.Is(err, errWork) {
		t.Errorf("InTx: %v", err)
	}

	env.wantRows(t, "0 0 0")
}
