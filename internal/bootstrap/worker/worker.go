// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker connects the parts of a worker, which runs agents in local workloads.
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/workeridentity"
	"go.tbhb.dev/afakt/internal/app/agent"
	"go.tbhb.dev/afakt/internal/app/workerreport"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/config"
	programs "go.tbhb.dev/afakt/internal/driver/programs/host"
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
			err := httpapi.Serve(ctx, own, cfg.Port)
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

		return temporalworker.Run(ctx, log, connect(ctx, lookup, platform, cfg, own),
			func(ctx context.Context) error {
				health := func() error { return httpapi.Serve(ctx, own, cfg.Port) }

				startup := workerreport.Startup{
					Name: cfg.WorkerName, Version: cfg.Version, Platform: platform,
					Post: link(ctx, lookup).Report,
				}

				return serve(ctx, own, open, startup, health)
			})
	}
}

// serve finishes the identity check and report before Temporal stops its poller.
func serve(
	ctx context.Context, log *slog.Logger, open workerreport.Open,
	startup workerreport.Startup, health func() error,
) error {
	check, cancel := context.WithCancel(ctx)

	var (
		identity *workerreport.Identity
		group    sync.WaitGroup
	)

	group.Go(func() {
		identity = workerreport.Acquire(check, log, open)
		if identity != nil {
			startup.Send(check, log, identity)
		}
	})

	err := health()

	cancel()

	group.Wait()

	if identity != nil {
		_ = identity.Close()
	}

	return err
}

// connect joins the parts of a worker that runs its launches as local workloads.
func connect(
	ctx context.Context,
	lookup func(string) (string, bool),
	platform string,
	cfg config.Config,
	log *slog.Logger,
) temporalworker.Options {
	workloads, here := localworkload.New(lookup, nil, nil)
	client := link(ctx, lookup)
	runner := agent.Runner{Run: workloads.RunMain, Repository: client.LaunchRepository, Log: log}

	return temporalworker.Options{
		Name: cfg.WorkerName, Version: cfg.Version,
		Address: cfg.TemporalAddress, Namespace: cfg.TemporalNamespace,
		Slot: app.WorkerSlot{Slot: here, Platform: platform},
		Log:  log, Harness: &activities.AgentHarness{
			Worker: cfg.WorkerName, Run: runner.Launch, View: workloads.View, Log: log, Beat: 0,
		},
	}
}

func link(ctx context.Context, lookup func(string) (string, bool)) *serverapi.Client {
	return serverapi.NewLink(func() (string, error) {
		found, err := config.LocalFolders(ctx, lookup)

		return found.Link, err
	})
}
