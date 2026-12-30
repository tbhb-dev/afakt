// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworker"
	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const serverLinkCheckName = "server-link"

type runnerFunc func(context.Context) error

// moduleDeps is what modules receive when wired into the worker.
type moduleDeps struct {
	name, version     string
	dataDir, linkPath string
	vmImage           string
	//nolint:forbidigo // Shared client for the local Unix socket server link.
	linkClient *http.Client
	health     health.Registry
	log        *slog.Logger
}

// moduleSet defines the wiring for the modules compiled into the worker.
type moduleSet struct {
	register func(context.Context, moduleDeps) ([]runnerFunc, error)
}

func defaultModules() moduleSet {
	return moduleSet{
		register: registerModules,
	}
}

// registerModules builds and registers every module of afakt-worker.
func registerModules(ctx context.Context, deps moduleDeps) ([]runnerFunc, error) {
	wire, err := worker.NewClientWithResponses(
		"http://afakt",
		worker.WithHTTPClient(deps.linkClient),
	)
	if err != nil {
		return nil, fmt.Errorf("connect workloads to the server: %w", err)
	}

	module := afaktworker.Connect(ctx, afaktworker.HostConfig{
		Name: deps.name, Version: deps.version, DataDir: deps.dataDir, LinkPath: deps.linkPath,
		VMImage: deps.vmImage,
	}, wire, deps.log)

	return []runnerFunc{module.Run}, nil
}

// program holds the health checks and background runners built by modules.go.
type program struct {
	checks  *health.Checklist
	modules []runnerFunc
}

func build(
	ctx context.Context,
	cfg workerConfig,
	version string,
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
		modules, err = mods.register(ctx, moduleDeps{
			name:       cfg.name,
			version:    version,
			dataDir:    cfg.dataDir,
			linkPath:   cfg.linkSocket,
			vmImage:    cfg.vmImage,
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
