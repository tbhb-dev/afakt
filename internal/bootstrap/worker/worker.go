// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker connects the parts of a worker, which runs agents in local workloads.
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker"
	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker/agentlaunches"
	"go.tbhb.dev/afakt/internal/adapter/outbound/hostresources"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/workeridentity"
	"go.tbhb.dev/afakt/internal/app/agent"
	"go.tbhb.dev/afakt/internal/app/workerreport"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/worker"
	programs "go.tbhb.dev/afakt/internal/driver/programs/host"
	"go.tbhb.dev/afakt/internal/support/health"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Run returns what starts the worker with its resolved configuration. lookup finds the
// settings for local workloads in the environment. Only a worker with a name takes launches.
func Run(
	lookup func(string) (string, bool),
) func(context.Context, *slog.Logger, config.Config) error {
	return run(lookup, programs.Driver{}.Platform())
}

// run is Run for a platform, so that a test on any system can run a named worker.
func run(
	lookup func(string) (string, bool), platform string,
) func(context.Context, *slog.Logger, config.Config) error {
	return func(ctx context.Context, log *slog.Logger, cfg config.Config) error {
		own := log.With("service", "worker", "source", cfg.Source)

		if cfg.WorkerName == "" {
			err := health.Serve(ctx, own, cfg.Port)
			if err != nil {
				return fmt.Errorf("worker: %w", err)
			}

			return nil
		}

		own = own.With("worker", cfg.WorkerName)

		open := func(ctx context.Context) (*workerreport.Identity, error) {
			paths, err := config.LocalFolders(ctx, lookup)
			if err != nil {
				return nil, err
			}

			return workeridentity.Open(ctx, own, paths.State)
		}

		opts, gate, _ := connect(ctx, lookup, platform, cfg, own)

		return temporalworker.Run(ctx, opts,
			func(ctx context.Context) error {
				probes := func() error { return health.Serve(ctx, own, cfg.Port) }

				var reserve worker.Resources

				reserve.CPUs, reserve.MemoryBytes = cfg.Worker.ReservedCPUs, cfg.Worker.ReservedBytes
				server := link(ctx, lookup)
				reporter := workerreport.Reporter{
					Name: cfg.WorkerName, Version: cfg.Version, Platform: platform,
					Reserve: reserve, Open: open,
					Host: hostresources.Host{}, Sender: server, Busy: gate.Busy,
					Folders: localworkload.Server(lookup), Ends: server,
					Starts: server, Room: room(lookup, gate),
				}

				return serve(ctx, own, reporter, probes)
			})
	}
}

// room says whether no launch and no other supervisor takes the worker's room,
// so that a start from the server can have it.
func room(
	lookup func(string) (string, bool), gate *app.Gate,
) func(context.Context) bool {
	_, here := localworkload.New(lookup, nil, nil)

	return func(ctx context.Context) bool {
		locks, err := here.Held(ctx)

		return err == nil && locks.Unread == nil && len(locks.Held) == 0 && !gate.Running()
	}
}

// serve reports beside the health check, and waits for the last report before
// Temporal stops its poller.
func serve(
	ctx context.Context, log *slog.Logger, reporter workerreport.Reporter, probes func() error,
) error {
	reporting, cancel := context.WithCancel(ctx)

	var group sync.WaitGroup

	group.Go(func() { reporter.Run(reporting, log) })

	err := probes()

	cancel()

	group.Wait()

	return err
}

// connect joins the parts of a worker that runs its launches as local workloads. It
// also returns the gate of the worker's slot, which the reports ask too, and the harness,
// whose run a test replaces.
func connect(
	ctx context.Context,
	lookup func(string) (string, bool),
	platform string,
	cfg config.Config,
	log *slog.Logger,
) (temporalworker.Options, *app.Gate, *activities.AgentHarness) {
	workloads, here := localworkload.New(lookup, nil, nil)
	client := link(ctx, lookup)
	runner := agent.Runner{
		Run: workloads.RunMain, View: workloads.View, Repository: client.LaunchRepository, Log: log,
	}

	harness := &activities.AgentHarness{Worker: cfg.WorkerName, Run: runner.Launch, Beat: 0}
	// The starts from the server that the folders still have take the slot too.
	gate := app.NewGate(app.Slots{here, localworkload.Server(lookup)}, platform, log)

	return temporalworker.Options{
		Name: cfg.WorkerName, Version: cfg.Version,
		Address: cfg.TemporalAddress, Namespace: cfg.TemporalNamespace,
		Gate: gate, Log: log, Work: agentlaunches.Work(harness),
	}, gate, harness
}

func link(ctx context.Context, lookup func(string) (string, bool)) *serverapi.Client {
	return serverapi.NewLink(func() (string, error) {
		found, err := config.LocalFolders(ctx, lookup)

		return found.Link, err
	})
}
