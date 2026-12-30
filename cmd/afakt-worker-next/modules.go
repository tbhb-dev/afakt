// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/health"
)

const serverLinkCheckName = "server-link"

type runnerFunc func(context.Context) error

// moduleDeps is what modules receive when wired into the worker.
type moduleDeps struct {
	name    string
	dataDir string
	//nolint:forbidigo // Shared client for the local Unix socket server link.
	linkClient *http.Client
	health     health.Registry
	log        *slog.Logger
}

// moduleSet defines the wiring for the modules compiled into the worker.
type moduleSet struct {
	register func(moduleDeps) ([]runnerFunc, error)
}

func defaultModules() moduleSet {
	return moduleSet{
		register: registerModules,
	}
}

// registerModules builds and registers every module of afakt-worker.
func registerModules(_ moduleDeps) ([]runnerFunc, error) {
	return nil, nil
}

// program holds the health checks and background runners built by modules.go.
type program struct {
	checks  *health.Checklist
	modules []runnerFunc
}

func build(
	cfg workerConfig,
	log *slog.Logger,
	conn connections,
	mods moduleSet,
) (*program, error) {
	checks := new(health.Checklist)
	checks.Ready(serverLinkCheckName, conn.link.ready)

	var (
		modules []runnerFunc
		err     error
	)

	if mods.register != nil {
		modules, err = mods.register(moduleDeps{
			name:       cfg.name,
			dataDir:    cfg.dataDir,
			linkClient: conn.link.client,
			health:     checks,
			log:        log,
		})
		if err != nil {
			return nil, fmt.Errorf("register modules: %w", err)
		}
	}

	return &program{
		checks:  checks,
		modules: modules,
	}, nil
}
