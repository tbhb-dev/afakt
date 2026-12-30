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

func registerWorkloads(deps moduleDeps, grants secrets.WorkloadGrants, hooks *moduleHooks) error {
	log := deps.log.With("module", "workloads")

	ctx, cancel := context.WithTimeout(deps.stopping, httpserver.Timeout)
	defer cancel()

	content, err := workloadsserver.OpenContent(ctx, deps.bus)
	// ast-grep-ignore: fault-handling-002 -- The store reopens the bucket on each operation.
	if err != nil {
		log.WarnContext(ctx, "workload output store unavailable at startup", "error", err)
	}

	module, err := workloadsserver.New(workloadsserver.Deps{
		DB: deps.db.For("workloads"), DeploymentID: deps.db.DeploymentID,
		Secrets: grants, Content: content, Project: projects.DefaultID,
		Version: deps.version, Log: log,
	})
	if err != nil {
		return fmt.Errorf("build workloads module: %w", err)
	}

	worker, err := workerapi.New(workerapi.Deps{
		Workloads: workerReports{Module: module, stopping: deps.stopping}, Log: log,
	})
	if err != nil {
		return fmt.Errorf("build worker routes: %w", err)
	}

	workload, err := workloadapi.New(workloadapi.Deps{Claims: module.Claims(), Log: log})
	if err != nil {
		return fmt.Errorf("build workload credential routes: %w", err)
	}

	people, err := workloadsapi.New(workloadsapi.Deps{Workloads: module, Log: log})
	if err != nil {
		return fmt.Errorf("build user workload routes: %w", err)
	}

	worker.RegisterHTTP(deps.linkMux)
	// Per-supervisor authorization on the link socket is deferred.
	workload.RegisterHTTP(deps.linkMux)
	people.RegisterHTTP(deps.apiMux)

	hooks.linkWatches = append(hooks.linkWatches, workerapi.ReportRoute)
	hooks.runners = append(hooks.runners, module.Run)

	return nil
}

type workerReports struct {
	*workloadsserver.Module

	stopping context.Context
}

func (w workerReports) Report(
	ctx context.Context, report workloads.Report,
) (workloads.Answer, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stop := context.AfterFunc(w.stopping, cancel)
	defer stop()

	return w.Module.Report(ctx, report)
}
