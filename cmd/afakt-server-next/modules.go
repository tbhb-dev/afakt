// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"crypto/x509"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	modelsapi "go.tbhb.dev/afakt/internal/httpapi/models"
	secretsapi "go.tbhb.dev/afakt/internal/httpapi/secrets"
	"go.tbhb.dev/afakt/internal/modules/audit"
	auditserver "go.tbhb.dev/afakt/internal/modules/audit/afaktserver"
	modelsserver "go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/projects"
	projectsserver "go.tbhb.dev/afakt/internal/modules/projects/afaktserver"
	secretsactions "go.tbhb.dev/afakt/internal/modules/secrets/actions"
	secretsserver "go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

const (
	natsDirName     = "nats"
	modelsLinkRoute = "POST /v1/llm/requests"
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
	temporal      client.Client
	registry      worker.Registry // Of the server's worker, for a module's RegisterTemporal.
	apiMux        *http.ServeMux
	linkMux       *http.ServeMux
	health        health.Registry
	audit         secretAuditLog
	secretKeyFile string
	folder        string
	home          string
	modelsDial    func(ctx context.Context, network, address string) (net.Conn, error)
	modelsRoots   *x509.CertPool
	stopping      <-chan struct{}
	version       string
}

// moduleHooks returns work that runs before listeners open, streaming link routes,
// and work that runs beside listeners until shutdown.
type moduleHooks struct {
	starts      []runnerFunc
	runners     []runnerFunc
	linkStreams []string
	linkWatches []string //exhaustruct:optional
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
			auditserver.Migrations(),
			projectsserver.Migrations(),
			secretsserver.Migrations(),
			modelsserver.Migrations(),
			workloadsserver.Migrations(),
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
	projectsMod, err := projectsserver.New(deps.db.For("projects"))
	if err != nil {
		return nil, nil, moduleHooks{}, fmt.Errorf("build projects module: %w", err)
	}

	auditLog := deps.audit
	if auditLog == nil {
		auditMod, auditErr := auditserver.New(deps.db.For("audit"), auditserver.SecretActions{
			Created: secretsactions.Created(),
			Granted: secretsactions.Granted(),
		})
		if auditErr != nil {
			return nil, nil, moduleHooks{}, fmt.Errorf("build audit module: %w", auditErr)
		}

		auditLog = auditMod
	}

	secretsMod, err := secretsserver.New(secretsserver.Deps{
		DB:           deps.db.For("secrets"),
		DeploymentID: deps.db.DeploymentID,
		Audit:        auditLog,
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
		ProjectID: projects.DefaultID,
		Log:       deps.log.With("module", "models"),
		Dial:      deps.modelsDial,
		Roots:     deps.modelsRoots,
	})
	if err != nil {
		return nil, nil, moduleHooks{}, fmt.Errorf("build models module: %w", err)
	}

	err = registerAPIRoutes(deps.log, deps.apiMux, secretsMod, modelsMod)
	if err != nil {
		return nil, nil, moduleHooks{}, err
	}

	modelsMod.RegisterHTTP(deps.linkMux)

	hooks := moduleHooks{
		starts:      []runnerFunc{projectsMod.EnsureDefault, secretsMod.Start},
		runners:     []runnerFunc{secretsMod.Run},
		linkStreams: []string{modelsLinkRoute},
	}

	err = registerWorkloads(deps, secretsMod.ForWorkloads(), &hooks)
	if err != nil {
		return nil, nil, moduleHooks{}, err
	}

	return secretsMod, modelsMod, hooks, nil
}

func registerAPIRoutes(
	log *slog.Logger,
	mux *http.ServeMux,
	secretsMod *secretsserver.Module,
	modelsMod *modelsserver.Module,
) error {
	secretsHandler, err := secretsapi.New(secretsapi.Deps{
		Log:       log.With("api", "secrets"),
		Secrets:   secretsMod.Facade(),
		ProjectID: projects.DefaultID,
	})
	if err != nil {
		return fmt.Errorf("build secrets routes: %w", err)
	}

	modelsHandler, err := modelsapi.New(modelsapi.Deps{
		Log:       log.With("api", "models"),
		Profiles:  modelsMod.Facade(),
		ProjectID: projects.DefaultID,
	})
	if err != nil {
		return fmt.Errorf("build models routes: %w", err)
	}

	secretsHandler.RegisterHTTP(mux)
	modelsHandler.RegisterHTTP(mux)

	return nil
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
	linkWatches []string
}

func build(
	stopping <-chan struct{}, log *slog.Logger, cfg serverConfig, version string,
	conn connections, mods moduleSet,
) (*program, error) {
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

	apiMux, linkMux := http.NewServeMux(), http.NewServeMux()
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
			temporal:      conn.workflows.temporal.Client,
			registry:      conn.workflows.worker,
			apiMux:        apiMux,
			linkMux:       linkMux,
			health:        checks,
			audit:         mods.audit,
			secretKeyFile: cfg.secretKeyFile,
			folder:        cfg.dataDir,
			home:          home,
			modelsDial:    nil,
			modelsRoots:   nil,
			stopping:      stopping,
			version:       version,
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
		linkWatches: hooks.linkWatches,
	}, nil
}
