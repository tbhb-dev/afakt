// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package storetest is the contract of the module's store, which SQLite and
// PostgreSQL both have to keep. It drives the store through the module's use
// cases, with a fake of the projects.
package storetest

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Open opens one new database through two pools, as two servers would, with the
// migrations of the module.
type Open func(t testing.TB) (first, second *database.DB)

// Run checks the store on the databases that open makes.
func Run(t *testing.T, postgres bool, open Open) {
	t.Helper()

	for name, check := range map[string]func(*testing.T, world){
		"saves a connection once":                     checkConnection,
		"saves an installation and its changes":       checkInstallation,
		"saves at once":                               checkSavesAtOnce,
		"adds a repository with its history":          checkAdd,
		"leaves nothing of a refused add":             checkRefusedAdds,
		"leaves nothing of a save without its event":  checkRefusedSaves,
		"leaves nothing of an add without its events": checkRefusedAddEvents,
		"leaves one record of adds at once":           checkAddsAtOnce,
		"refuses rows that mix records":               checkMixedRows,
		"holds a save back while an add has it":       checkLock,
		"agrees with a model":                         checkModel,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			first, second := open(t)
			projects := &projectsFake{mutex: sync.Mutex{}, known: nil, failure: nil, meet: nil}
			check(t, world{
				first:    newServer(first, projects),
				second:   newServer(second, projects),
				projects: projects,
				postgres: postgres,
			})
		})
	}
}

// server has the use cases of one server over its pool.
type server struct {
	connections   *app.Connections
	installations *app.Installations
	repositories  *app.Repositories
	handle        *database.Handle
}

func newServer(db *database.DB, projects app.Projects) server {
	handle := db.For("forge")
	records := store.New(handle)

	return server{
		connections:   app.NewConnections(records, time.Now),
		installations: app.NewInstallations(records, time.Now),
		repositories:  app.NewRepositories(records, projects, time.Now),
		handle:        handle,
	}
}

// world is two servers on one database, and the projects that they ask.
type world struct {
	first, second server
	projects      *projectsFake
	postgres      bool
}

// projectsFake stands for the module projects.
type projectsFake struct {
	mutex   sync.Mutex
	known   []string
	failure error
	// meet holds each question until as many others have come, so that the adds
	// after them run at once.
	meet *sync.WaitGroup
}

// Exists implements app.Projects.
func (p *projectsFake) Exists(_ context.Context, projectID string) (bool, error) {
	p.mutex.Lock()
	found, failure, meet := slices.Contains(p.known, projectID), p.failure, p.meet
	p.mutex.Unlock()

	if meet != nil {
		meet.Done()
		meet.Wait()
	}

	return found, errors.Join(failure)
}

// add makes a project that exists.
func (p *projectsFake) add() string {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	identifier := typeid.New("project", time.Now(), idbytes.New())
	p.known = append(p.known, identifier)

	return identifier
}

const (
	forgeAddress = "https://forge.test"
	forgeKind    = "github"
	accountName  = "owner"
	repoName     = "repo"
)

// installed saves a connection to the forge at an address, and an installation
// of it.
func (s server) installed(
	test reporter, address, externalID string, state forge.InstallationState,
) (forge.Connection, forge.Installation) {
	test.Helper()

	connection, err := s.connections.Save(test.Context(),
		forge.Connection{ID: "", Kind: forgeKind, Address: address})
	must(test, err)

	installation, err := s.installations.Save(test.Context(), forge.Installation{
		ID: "", ConnectionID: connection.ID, ExternalID: externalID,
		Account: accountName, State: state,
	})
	must(test, err)

	return connection, installation
}

func newRepository(address, installation, external string) forge.NewRepository {
	return forge.NewRepository{
		ForgeAddress:           address,
		InstallationExternalID: installation,
		ExternalID:             external,
		Name:                   repoName,
		Address:                strings.TrimSuffix(address, "/") + "/owner/repo",
	}
}
