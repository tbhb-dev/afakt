// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of projects:
// the table of projects, project lookups, and ensuring the implicit default project on startup.
package afaktserver

import (
	"context"
	"errors"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/projects/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
)

var errIncomplete = errors.New("projects needs a database")

// Module is the module of projects in the server.
type Module struct{ store *store.Store }

// New returns the module backed by db. The server makes the tables of [Migrations]
// before [Module.EnsureDefault].
func New(db *database.Handle) (*Module, error) {
	if db == nil {
		return nil, errIncomplete
	}

	return &Module{store: store.New(db)}, nil
}

// Migrations returns the files that make the module's tables. The server also needs
// those of the outbox and the history, which each new or changed project goes into.
func Migrations() fs.FS { return store.Migrations() }

// EnsureDefault inserts the default project if it does not exist yet.
func (m *Module) EnsureDefault(ctx context.Context) error {
	return m.store.EnsureDefaultProject(ctx)
}

// Project reads a project by name or ID.
func (m *Module) Project(ctx context.Context, ref string) (projects.Project, error) {
	return m.store.ReadProject(ctx, ref)
}
