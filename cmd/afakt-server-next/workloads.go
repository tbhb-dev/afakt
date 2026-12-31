// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"

	workerapi "go.tbhb.dev/afakt/internal/httpapi/worker"
	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workload"
	workloadsapi "go.tbhb.dev/afakt/internal/httpapi/workloads"
	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	workloadsserver "go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
)

func registerWorkloads(
	deps moduleDeps, grants secrets.WorkloadGrants, hooks *moduleHooks,
) (*workloadsserver.Module, error) {
	log := deps.log.With("module", "workloads")

	ctx, cancel := context.WithTimeout(context.Background(), httpserver.Timeout)
	defer cancel()

	module, err := workloadsserver.NewWithContent(ctx, deps.bus, workloadsserver.Deps{
		DB: deps.db.For("workloads"), DeploymentID: deps.db.DeploymentID,
		Secrets: grants, Content: nil, Project: projects.DefaultID,
		Version: deps.version, Log: log,
	})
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

	people, err := workloadsapi.New(workloadsapi.Deps{Workloads: module, Log: log})
	if err != nil {
		return nil, fmt.Errorf("build user workload routes: %w", err)
	}

	worker.RegisterHTTP(deps.linkMux)
	// Per-supervisor authorization on the link socket is deferred.
	workload.RegisterHTTP(deps.linkMux)
	people.RegisterHTTP(deps.apiMux)

	hooks.linkWatches = append(hooks.linkWatches, workerapi.ReportRoute)
	hooks.apiLimits = map[string]int64{workloadsapi.InputRoute: workloadsapi.InputLimit}
	hooks.runners = append(hooks.runners, module.Run)

	return module, nil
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
