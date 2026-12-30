// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/audit"
	modelsserver "go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	secretsserver "go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

const (
	natsDirName     = "nats"
	defaultProject  = "project_01kc000000e008000000000001" // The database's migrations add it.
	modelsLinkRoute = "POST /v1/llm/requests"
)

var errAuditUnavailable = errors.New(
	"audit store is not wired yet: refusing to start without secret audit logging",
)

type runnerFunc func(context.Context) error

// secretAuditLog matches what secretsserver.Deps.Audit requires without importing
// another module's internal package.
type secretAuditLog interface {
	AppendSecretAudit(ctx context.Context, entry audit.Entry) error
	HasSecretCreation(ctx context.Context, secretID string) (bool, error)
}

// moduleDeps is what modules receive when wired into the server.
type moduleDeps struct {
	log           *slog.Logger
	db            *database.DB
	hold          ownership.Hold
	bus           nats.Bus
	apiMux        *http.ServeMux
	linkMux       *http.ServeMux
	health        health.Registry
	audit         secretAuditLog
	secretKeyFile string
	folder        string
	home          string
	modelsDial    func(ctx context.Context, network, address string) (net.Conn, error)
	modelsRoots   *x509.CertPool
}

// moduleHooks returns work that runs before listeners open, streaming link routes,
// and work that runs beside listeners until shutdown.
type moduleHooks struct {
	starts      []runnerFunc
	runners     []runnerFunc
	linkStreams []string
}

// moduleSet defines the migrations and wiring for the modules compiled into the server.
type moduleSet struct {
	migrations []fs.FS
	audit      secretAuditLog
	register   func(moduleDeps) (moduleHooks, error)
}

func defaultModules() moduleSet {
	return moduleSet{
		migrations: []fs.FS{
			secretsserver.Migrations(),
			modelsserver.Migrations(),
		},
		audit:    nil,
		register: registerModules,
	}
}

// registerModules builds and registers every module of afakt-server.
func registerModules(deps moduleDeps) (moduleHooks, error) {
	_, _, hooks, err := wireModules(deps)

	return hooks, err
}

func wireModules(
	deps moduleDeps,
) (*secretsserver.Module, *modelsserver.Module, moduleHooks, error) {
	if deps.audit == nil {
		return nil, nil, moduleHooks{}, errAuditUnavailable
	}

	secretsMod, err := secretsserver.New(secretsserver.Deps{
		DB:           deps.db.For("secrets"),
		DeploymentID: deps.db.DeploymentID,
		Audit:        deps.audit,
		Hold:         deps.hold,
		KeyFile:      deps.secretKeyFile,
		Folder:       deps.folder,
		Home:         deps.home,
		Log:          deps.log.With("module", "secrets"),
	})
	if err != nil {
		return nil, nil, moduleHooks{}, fmt.Errorf("build secrets module: %w", err)
	}

	modelsMod, err := modelsserver.New(modelsserver.Deps{
		DB:        deps.db.For("models"),
		Secrets:   secretsMod.ForGateway(),
		ProjectID: defaultProject,
		Log:       deps.log.With("module", "models"),
		Dial:      deps.modelsDial,
		Roots:     deps.modelsRoots,
	})
	if err != nil {
		return nil, nil, moduleHooks{}, fmt.Errorf("build models module: %w", err)
	}

	modelsMod.RegisterHTTP(deps.linkMux)

	return secretsMod, modelsMod, moduleHooks{
		starts:      []runnerFunc{secretsMod.Start},
		runners:     []runnerFunc{secretsMod.Run},
		linkStreams: []string{modelsLinkRoute},
	}, nil
}

// program holds the shared bus, muxes, health checks, and background runners built
// by modules.go. The link mux stays separate from its listener so a future TLS
// listener for remote workers can serve the same mux.
type program struct {
	bus         nats.Bus
	apiMux      *http.ServeMux
	linkMux     *http.ServeMux
	checks      *health.Checklist
	starts      []runnerFunc
	modules     []runnerFunc
	linkStreams []string
}

func build(log *slog.Logger, cfg serverConfig, conn connections, mods moduleSet) (*program, error) {
	// The data folder lock keeps a second server off this NATS store directory.
	bus, err := nats.Start(filepath.Join(cfg.dataDir, natsDirName))
	if err != nil {
		return nil, fmt.Errorf("start event bus: %w", err)
	}

	err = bus.EnableStreams()
	if err != nil {
		bus.Stop()

		return nil, fmt.Errorf("enable event streams: %w", err)
	}

	apiMux := http.NewServeMux()
	linkMux := http.NewServeMux()
	checks := new(health.Checklist)

	checks.Ready("database", conn.db.Connected)
	checks.Ready("nats", bus.Connected)

	home, _ := os.UserHomeDir() // The server also works without one.

	var hooks moduleHooks
	if mods.register != nil {
		hooks, err = mods.register(moduleDeps{
			log:           log,
			db:            conn.db,
			hold:          conn.hold,
			bus:           bus,
			apiMux:        apiMux,
			linkMux:       linkMux,
			health:        checks,
			audit:         mods.audit,
			secretKeyFile: cfg.secretKeyFile,
			folder:        cfg.dataDir,
			home:          home,
			modelsDial:    nil,
			modelsRoots:   nil,
		})
		if err != nil {
			bus.Stop()

			return nil, fmt.Errorf("register modules: %w", err)
		}
	}

	return &program{
		bus:         bus,
		apiMux:      apiMux,
		linkMux:     linkMux,
		checks:      checks,
		starts:      hooks.starts,
		modules:     hooks.runners,
		linkStreams: hooks.linkStreams,
	}, nil
}
