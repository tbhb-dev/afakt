// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"path/filepath"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/projects"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

const natsDirName = "nats"

type runnerFunc func(context.Context) error

// moduleDeps is what modules receive when wired into the server.
type moduleDeps struct {
	log      *slog.Logger
	db       *database.DB
	hold     ownership.Hold
	bus      nats.Bus
	temporal client.Client
	registry worker.Registry // Of the server's worker, for a module's RegisterTemporal.
	apiMux   *http.ServeMux
	linkMux  *http.ServeMux
	health   health.Registry
	folder   string
}

// moduleStarter starts a module before listeners open. When a later start fails,
// stop runs in reverse order with a canceled context.
type moduleStarter struct {
	start runnerFunc
	stop  runnerFunc
}

// moduleHooks returns work that runs before listeners open, streaming link routes,
// and work that runs beside listeners until shutdown.
type moduleHooks struct {
	starts      []moduleStarter
	runners     []runnerFunc
	linkStreams []string
}

// moduleSet defines the migrations and wiring for the modules compiled into the server.
type moduleSet struct {
	migrations []fs.FS
	register   func(moduleDeps) (moduleHooks, error)
}

func defaultModules() moduleSet {
	return moduleSet{migrations: []fs.FS{workloadsserver.Migrations()}, register: registerModules}
}

// registerModules builds and registers every module of afakt-server-next. A module adds its
// migrations to [defaultModules], and its wiring here.
func registerModules(deps moduleDeps) (moduleHooks, error) {
	workloads := workloadsserver.New(deps.db, projects.DefaultID)

	handler, err := workloadapi.New(
		workloadapi.Deps{Workloads: workloads, Log: deps.log.With("api", "workloads")},
	)
	if err != nil {
		return moduleHooks{}, fmt.Errorf("build workload routes: %w", err)
	}

	handler.RegisterHTTP(deps.apiMux)

	return moduleHooks{starts: nil, runners: nil, linkStreams: nil}, nil
}

// program holds the shared bus, muxes, health checks, and background runners built
// by modules.go. The link mux stays separate from its listener so a future TLS
// listener for remote workers can serve the same mux.
type program struct {
	bus         nats.Bus
	apiMux      *http.ServeMux
	linkMux     *http.ServeMux
	checks      *health.Checklist
	starts      []moduleStarter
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

	var hooks moduleHooks
	if mods.register != nil {
		hooks, err = mods.register(moduleDeps{
			log:      log,
			db:       conn.db,
			hold:     conn.hold,
			bus:      bus,
			temporal: conn.workflows.temporal.Client,
			registry: conn.workflows.worker,
			apiMux:   apiMux,
			linkMux:  linkMux,
			health:   checks,
			folder:   cfg.dataDir,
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
