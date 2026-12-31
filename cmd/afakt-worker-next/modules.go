// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
	"log/slog"

	adminapi "go.tbhb.dev/afakt/internal/httpapi/admin"
	secretsworker "go.tbhb.dev/afakt/internal/modules/secrets/afaktworker"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworker"
	"go.tbhb.dev/afakt/internal/platform/health"
)

const serverCheckName = "server"

type runnerFunc func(context.Context) error

// moduleDeps is what modules receive when wired into the worker.
type moduleDeps struct {
	version           string
	dataDir, linkPath string
	vmImage           string
	keyInFile         bool
	health            health.Registry
	log               *slog.Logger
}

// wired is what the modules give the program: its runners, and what the worker's
// own API calls.
type wired struct {
	runners []runnerFunc
	worker  adminapi.Worker // Nil without one, which leaves the socket closed.
}

// moduleSet defines the wiring for the modules compiled into the worker.
type moduleSet struct {
	register func(context.Context, moduleDeps) (wired, error)
}

func defaultModules() moduleSet {
	return moduleSet{
		register: registerModules,
	}
}

// registerModules builds and registers every module of afakt-worker.
func registerModules(ctx context.Context, deps moduleDeps) (wired, error) {
	module := afaktworker.Connect(ctx, afaktworker.HostConfig{
		Version: deps.version, DataDir: deps.dataDir, LinkPath: deps.linkPath,
		VMImage: deps.vmImage, KeyInFile: deps.keyInFile,
	}, secretsworker.New(), deps.log)

	// The worker is ready once its server has taken a report from this program.
	deps.health.Ready(serverCheckName, func(context.Context) bool { return module.Ready() })

	return wired{runners: []runnerFunc{module.Run}, worker: module}, nil
}

// program holds the health checks and background runners built by modules.go.
type program struct {
	checks  *health.Checklist
	modules []runnerFunc
	worker  adminapi.Worker
}

func build(
	ctx context.Context,
	cfg workerConfig,
	version string,
	log *slog.Logger,
	mods moduleSet,
) (*program, error) {
	checks := new(health.Checklist)

	var (
		built wired
		err   error
	)

	if mods.register != nil {
		built, err = mods.register(ctx, moduleDeps{
			version:   version,
			dataDir:   cfg.dataDir,
			linkPath:  cfg.linkSocket,
			vmImage:   cfg.vmImage,
			keyInFile: cfg.keyInFile,
			health:    checks,
			log:       log,
		})
		if err != nil {
			return nil, fmt.Errorf("register modules: %w", err)
		}
	}

	return &program{
		checks:  checks,
		modules: built.runners,
		worker:  built.worker,
	}, nil
}
