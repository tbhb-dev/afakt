// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktserver is what afakt-server gets from the module of secrets: the grants of
// the LLM gateway and of workloads, and the tables of secrets.
package afaktserver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/agylogin"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/claudecode"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/codexlogin"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/githubapp"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/githubpackages"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/githubtoken"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/encrypted"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/sshkey"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/vendortool"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

var (
	errIncomplete = errors.New(
		"secrets needs a database and its ID, an audit log, the server's lock, and a log",
	)

	errNotStarted = fmt.Errorf("%w: the module of secrets hasn't started",
		secrets.ErrSecretStoreUnavailable)
)

// Deps is what the module needs from the server.
type Deps struct {
	DB *database.Handle // bound to this module
	// DeploymentID names the database, apart from any other. The database's own
	// DeploymentID method is one.
	DeploymentID func(context.Context) (string, error)
	// Audit keeps the audit entries of secrets.
	Audit app.AuditLog
	// Hold is what the server holds of its database. The server also holds the lock of
	// Folder.
	Hold ownership.Hold
	// KeyFile has the key under which the database keeps the values, encrypted. Without
	// it, they're in the system's store.
	KeyFile string
	// Folder is the server's data folder, without which it can create no secret. Home is
	// the person's home, where a vendor's tool can be. Either can be empty.
	Folder, Home string
	Log          *slog.Logger
}

// Module is the module of secrets in the server.
type Module struct {
	deps      Deps
	database  startDatabase
	values    app.ValueStore
	providers map[secrets.Type]app.Provider
	running   atomic.Pointer[running]
}

// running is what a module has once it has started.
type running struct {
	service *app.Service
	creator *app.Creator
}

// startDatabase is what the service needs at its start, of which the module's store has
// the records.
type startDatabase struct {
	store.Store
	app.AuditLog

	deploymentID func(context.Context) (string, error)
}

func (d startDatabase) DeploymentID(ctx context.Context) (string, error) {
	return d.deploymentID(ctx)
}

// New returns the module. It reads the key file, and nothing else. The server makes the
// tables of [Migrations] before [Module.Start].
func New(deps Deps) (*Module, error) {
	if deps.DB == nil || deps.DeploymentID == nil || deps.Audit == nil ||
		deps.Hold.Lock == nil || deps.Log == nil {
		return nil, errIncomplete
	}

	records := store.New(deps.DB)

	var values app.ValueStore

	if deps.KeyFile == "" {
		values = secretstore.New()
	} else {
		key, err := encrypted.ReadKey(deps.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("set up secrets: %w", err)
		}

		values = encrypted.New(records, key)
	}

	return &Module{
		deps:      deps,
		database:  startDatabase{records, deps.Audit, deps.DeploymentID},
		values:    values,
		providers: providers(deps.Home),
		running:   atomic.Pointer[running]{},
	}, nil
}

// providers are what creates each type of secret that a person doesn't give the server as
// it is. A vendor's tool can be in home.
func providers(home string) map[secrets.Type]app.Provider {
	byType := make(map[secrets.Type]app.Provider)

	byType[secrets.AgyLogin] = agylogin.New(agylogin.Agy(home))
	byType[secrets.ClaudeCodeOAuthToken] = claudecode.New(claudecode.Claude(home))
	byType[secrets.CodexLogin] = codexlogin.New(codexlogin.Codex(home))
	byType[secrets.GitHubApp] = githubapp.New()
	byType[secrets.GitHubPackagesToken] = githubpackages.New(nil, nil)
	byType[secrets.GitHubToken] = githubtoken.New()
	byType[secrets.SSHKey] = sshkey.New()

	return byType
}

// Migrations returns the files that make the module's tables.
func Migrations() fs.FS { return store.Migrations() }

// Start deletes what an interrupted create left, and clears the folders of vendors'
// tools. The grants of the module work from here on.
func (m *Module) Start(ctx context.Context) error {
	deps := m.deps

	service, err := app.Start(
		ctx, deps.Log, m.database, deps.Hold.Lock, deps.Hold.Sole, m.values,
	)
	if err != nil {
		return fmt.Errorf("start secrets: %w", err)
	}

	// Without its folders, the server starts, and can create no secret.
	homes, err := vendortool.PrepareSignIns(ctx, deps.Log, deps.Folder)
	refusal := app.Refusal(deps.DB.Postgres(), deps.KeyFile != "", err)
	m.running.Store(&running{service, app.NewCreator(service, m.providers, homes, refusal)})

	return nil
}

// CreateSecret checks and stores a new secret through the module's creator.
func (m *Module) CreateSecret(
	ctx context.Context, projectID, name string, kind secrets.Type,
	data secrets.Data, actor string, skipCheck bool,
) (secrets.Secret, error) {
	started, err := m.started()
	if err != nil {
		return secrets.Secret{}, err
	}

	var request secrets.NewSecret

	request.Record.ProjectID, request.Record.Name, request.Record.Type = projectID, name, kind
	request.Data, request.Actor, request.SkipCheck = data, actor, skipCheck

	record, err := started.creator.Create(ctx, request)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("create secret: %w", err)
	}

	return record, nil
}

// Run waits until ctx ends, and then for the secrets that are being saved.
func (m *Module) Run(ctx context.Context) error {
	started, err := m.started()
	if err != nil {
		return err
	}

	<-ctx.Done()

	wait, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute+app.SaveLimit)
	defer cancel()

	// A server that lost its lock can save nothing, so its renewals end now.
	if errors.Is(m.deps.Hold.Lock.Held(wait), ownership.ErrServerLockLost) {
		started.creator.CancelRenewals()
	}

	err = started.creator.Shutdown(wait)
	if err != nil {
		return fmt.Errorf("stop secrets: %w", err)
	}

	return nil
}

func (m *Module) started() (*running, error) {
	started := m.running.Load()
	if started == nil {
		return nil, errNotStarted
	}

	return started, nil
}
