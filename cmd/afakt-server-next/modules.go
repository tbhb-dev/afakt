// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/events/nats"
	"go.tbhb.dev/afakt/internal/platform/health"
)

const natsDirName = "nats"

type runnerFunc func(context.Context) error

// moduleDeps is what modules receive when wired into the server.
type moduleDeps struct {
	db      *database.DB
	bus     nats.Bus
	apiMux  *http.ServeMux
	linkMux *http.ServeMux
	health  health.Registry
}

// moduleSet defines the migrations and wiring for the modules compiled into the server.
type moduleSet struct {
	migrations []fs.FS
	register   func(moduleDeps) ([]runnerFunc, error)
}

func defaultModules() moduleSet {
	return moduleSet{
		migrations: nil,
		register:   registerModules,
	}
}

// registerModules builds and registers every module of afakt-server.
func registerModules(_ moduleDeps) ([]runnerFunc, error) {
	return nil, nil
}

// program holds the shared bus, muxes, health checks, and background runners built
// by modules.go. The link mux stays separate from its listener so a future TLS
// listener for remote workers can serve the same mux.
type program struct {
	bus     nats.Bus
	apiMux  *http.ServeMux
	linkMux *http.ServeMux
	checks  *health.Checklist
	modules []runnerFunc
}

func build(cfg serverConfig, conn connections, mods moduleSet) (*program, error) {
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

	var modules []runnerFunc
	if mods.register != nil {
		modules, err = mods.register(moduleDeps{
			db:      conn.db,
			bus:     bus,
			apiMux:  apiMux,
			linkMux: linkMux,
			health:  checks,
		})
		if err != nil {
			bus.Stop()

			return nil, fmt.Errorf("register modules: %w", err)
		}
	}

	return &program{
		bus:     bus,
		apiMux:  apiMux,
		linkMux: linkMux,
		checks:  checks,
		modules: modules,
	}, nil
}
