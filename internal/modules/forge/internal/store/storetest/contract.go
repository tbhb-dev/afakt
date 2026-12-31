// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package storetest is the contract of the module's store, which SQLite and
// PostgreSQL both have to keep. It drives the store through the module's use
// cases, with a fake of the projects.
package storetest

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/store"
	"go.tbhb.dev/afakt/internal/modules/projects"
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
		"saves a provider once":                       checkProvider,
		"keeps two providers at one address apart":    checkTwoProviders,
		"keeps one kind of forge at an address":       checkKindsAtOnce,
		"refuses a connection ID of two providers":    checkSharedConnectionID,
		"saves a connection and its changes":          checkConnection,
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
			fake := &projectsFake{
				mutex: sync.Mutex{}, known: make(map[string]projects.Project),
				failure: nil, meet: nil,
			}
			check(t, world{
				first:    newServer(first, fake),
				second:   newServer(second, fake),
				projects: fake,
				postgres: postgres,
			})
		})
	}
}

// server has the use cases of one server over its pool.
type server struct {
	providers    *app.Providers
	connections  *app.Connections
	repositories *app.Repositories
	handle       *database.Handle
}

func newServer(db *database.DB, projects app.Projects) server {
	handle := db.For("forge")
	records := store.New(handle)

	return server{
		providers:    app.NewProviders(records, time.Now),
		connections:  app.NewConnections(records, time.Now),
		repositories: app.NewRepositories(records, projects, time.Now),
		handle:       handle,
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
	known   map[string]projects.Project
	failure error
	// meet holds each question until as many others have come, so that the adds
	// after them run at once.
	meet *sync.WaitGroup
}

// Project implements app.Projects.
func (p *projectsFake) Project(_ context.Context, ref string) (projects.Project, error) {
	p.mutex.Lock()
	record, found := p.known[ref]
	failure, meet := p.failure, p.meet
	p.mutex.Unlock()

	if meet != nil {
		meet.Done()
		meet.Wait()
	}

	switch {
	case failure != nil:
		return projects.Project{}, failure
	case !found:
		return projects.Project{}, projects.ErrNotFound
	default:
		return record, nil
	}
}

// add makes a project that exists.
func (p *projectsFake) add() projects.Project {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	identifier := typeid.New("project", time.Now(), idbytes.New())
	record := projects.Project{
		ID: identifier, Name: "example-" + strings.TrimPrefix(identifier, "project_"),
		Revision: 1, CreatedAt: time.Time{}, UpdatedAt: time.Time{},
	}
	p.known[record.ID], p.known[record.Name] = record, record

	return record
}

const (
	forgeAddress = "https://forge.test"
	forgeKind    = "github"
	accountName  = "owner"
	repoName     = "repo"
	appID        = "100"
	otherAppID   = "200"
)

// newProvider is a provider that's about to be saved.
func newProvider(kind, address, externalID string) forge.Provider {
	return forge.Provider{ID: "", Kind: kind, Address: address, ExternalID: externalID}
}

// saveConnection saves a provider at an address and a connection to it.
func (s server) saveConnection(
	test reporter, address, externalID string, state forge.ConnectionState,
) (forge.Provider, forge.Connection) {
	test.Helper()

	provider, err := s.providers.Save(test.Context(), newProvider(forgeKind, address, appID))
	must(test, err)

	connection, err := s.connections.Save(test.Context(), forge.Connection{
		ID: "", ProviderID: provider.ID, ExternalID: externalID,
		Account: accountName, State: state,
	})
	must(test, err)

	return provider, connection
}

func newRepository(address, connection, external string) forge.NewRepository {
	return forge.NewRepository{
		ForgeAddress:         address,
		ConnectionExternalID: connection,
		ExternalID:           external,
		Name:                 repoName,
		Address:              strings.TrimSuffix(address, "/") + "/owner/repo",
	}
}
