// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker connects the parts of a worker, which runs agents in local workloads.
package worker

import (
	"context"
	"fmt"
	"log/slog"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Run returns what starts the worker with its resolved configuration. lookup finds the
// settings for local workloads in the environment. Only a worker with a name takes launches.
func Run(
	lookup func(string) (string, bool),
) func(context.Context, *slog.Logger, config.Config) error {
	return func(ctx context.Context, log *slog.Logger, cfg config.Config) error {
		own := log.With("service", "worker", "source", cfg.Source)

		if cfg.WorkerName == "" {
			err := httpapi.Serve(ctx, own, cfg.Port)
			if err != nil {
				return fmt.Errorf("worker: %w", err)
			}

			return nil
		}

		own = own.With("worker", cfg.WorkerName)
		workloads, here := localworkload.New(lookup, nil)

		return temporalworker.Run(ctx, log, temporalworker.Options{
			Name: cfg.WorkerName, Version: cfg.Version,
			Address: cfg.TemporalAddress, Namespace: cfg.TemporalNamespace,
			Slot: here, Log: own, Harness: harness(workloads, cfg.WorkerName, own),
		}, func(ctx context.Context) error { return httpapi.Serve(ctx, own, cfg.Port) })
	}
}

// harness runs the launches of the worker with this name as local workloads.
func harness(workloads app.Service, name string, log *slog.Logger) *activities.AgentHarness {
	agent := app.Agent{Run: workloads.RunMain, Log: log}

	return &activities.AgentHarness{
		Worker: name, Run: agent.Launch, View: workloads.View, Log: log, Beat: 0,
	}
}
