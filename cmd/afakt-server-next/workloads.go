// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	workerapi "go.tbhb.dev/afakt/internal/httpapi/worker"
	workersapi "go.tbhb.dev/afakt/internal/httpapi/workers"
	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workload"
	workloadsapi "go.tbhb.dev/afakt/internal/httpapi/workloads"
	distribserver "go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
)

// imageCacheDir is the folder of the images, in the server's data folder. A worker with the
// same data folder has the same cache.
const imageCacheDir = "cache"

func registerWorkloads(
	deps moduleDeps, grants secrets.WorkloadGrants, records audit.Logger, hooks *moduleHooks,
) (*workloadsserver.Module, error) {
	log := deps.log.With("module", "workloads")

	ctx, cancel := context.WithTimeout(context.Background(), httpserver.Timeout)
	defer cancel()

	server := workloadsserver.Deps{
		DB: deps.db.For("workloads"), DeploymentID: deps.db.DeploymentID,
		Secrets: grants, Content: nil, Project: projects.DefaultID,
		Signatures: distribserver.New(), Registry: nil,
		CacheDir: filepath.Join(deps.folder, imageCacheDir),
		Version:  deps.version, Audit: records, Now: deps.now, Log: log,
	}
	if deps.standIn != nil {
		deps.standIn(&server)
	}

	module, err := workloadsserver.NewWithContent(ctx, deps.bus, server)
	if err != nil {
		return nil, fmt.Errorf("build workloads module: %w", err)
	}

	worker, err := workerapi.NewHandler(workerapi.Deps{
		Workloads: workerReports{Module: module}, Log: log,
	})
	if err != nil {
		return nil, fmt.Errorf("build worker routes: %w", err)
	}

	workload, err := workloadapi.New(workloadapi.Deps{Claims: module.Claims(), Log: log})
	if err != nil {
		return nil, fmt.Errorf("build workload credential routes: %w", err)
	}

	err = registerPeopleRoutes(deps, module, log)
	if err != nil {
		return nil, err
	}

	worker.RegisterHTTP(deps.linkMux)
	// Per-supervisor authorization on the link socket is deferred.
	workload.RegisterHTTP(deps.linkMux)

	hooks.linkWatches = append(hooks.linkWatches, workerapi.ReportRoute, workerapi.ImageFileRoute)
	hooks.apiLimits = map[string]int64{workloadsapi.InputRoute: workloadsapi.InputLimit}
	hooks.runners = append(hooks.runners, module.Run)

	return module, nil
}

// registerPeopleRoutes adds the routes of workloads and of workers for people and
// programs to the API socket.
func registerPeopleRoutes(
	deps moduleDeps, module *workloadsserver.Module, log *slog.Logger,
) error {
	people, err := workloadsapi.New(workloadsapi.Deps{Workloads: module, Log: log})
	if err != nil {
		return fmt.Errorf("build user workload routes: %w", err)
	}

	// Without the lock on its database, a server has no workers.
	var directory workersapi.Directory
	if deps.hold.Sole {
		directory = module.Directory()
	}

	if directory != nil {
		directory = workerDirectory{Directory: directory, module: module}
	}

	workers, err := workersapi.New(workersapi.Deps{Workers: directory, Log: log})
	if err != nil {
		return fmt.Errorf("build worker directory routes: %w", err)
	}

	people.RegisterHTTP(deps.apiMux)
	workers.RegisterHTTP(deps.apiMux)

	return nil
}

// workerReports ends the wait of a report when the link listener begins to stop.
type workerReports struct {
	*workloadsserver.Module
}

func (w workerReports) Report(
	ctx context.Context, report workloads.Report,
) (workloads.Answer, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		select {
		case <-httpserver.Stopping(ctx):
			cancel()
		case <-ctx.Done():
		}
	}()

	return w.Module.Report(ctx, report)
}
