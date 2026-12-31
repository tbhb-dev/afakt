// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of forge: the tables of
// forge providers, connections, integrations and repositories, and the use cases over
// them.
package afaktserver

import (
	"errors"
	"io/fs"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
)

var errIncomplete = errors.New("forge needs a database and the projects")

// Deps is what the module needs from the server.
type Deps struct {
	DB *database.Handle // bound to this module
	// Projects looks up the project that a repository goes into.
	Projects app.Projects
}

// Module is the module of forge in the server.
type Module struct {
	providers    *app.Providers
	connections  *app.Connections
	repositories *app.Repositories
}

// New returns the module. The server makes the tables of [Migrations] before the first
// use of its records.
func New(deps Deps) (*Module, error) {
	if deps.DB == nil || deps.Projects == nil {
		return nil, errIncomplete
	}

	records := store.New(deps.DB)

	return &Module{
		providers:    app.NewProviders(records, time.Now),
		connections:  app.NewConnections(records, time.Now),
		repositories: app.NewRepositories(records, deps.Projects, time.Now),
	}, nil
}

// Migrations returns the files that make the module's tables. The server also needs
// those of the outbox and the history, which each new or changed record goes into.
func Migrations() fs.FS { return store.Migrations() }
