// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

type agentWorker interface {
	RegisterWorkflow(wf any)
	RegisterActivity(act any)
	Start() error
	Stop()
}

type workerDeps struct {
	dial      func(context.Context, client.Options) (client.Client, error)
	newWorker func(client.Client, string, worker.Options) agentWorker
	checksum  func(string)
	serve     func(context.Context, *slog.Logger, uint16) error
	runner    app.RunMain
	view      func(context.Context, string) (workload.LocalView, error)
	wait      func(context.Context, func(string, ...any), string) error
}

// Run returns what starts the worker with its resolved configuration. lookup finds the
// settings for local workloads in the environment.
func Run(
	lookup func(string) (string, bool),
) func(context.Context, *slog.Logger, config.Config) error {
	return func(ctx context.Context, log *slog.Logger, cfg config.Config) error {
		workloads, here := localworkload.New(lookup, nil)

		if cfg.WorkerName != "" {
			err := here.Wait(ctx, log.Info, cfg.WorkerName)
			if err != nil {
				return fmt.Errorf("worker: %w", err)
			}
		}

		return run(ctx, log, cfg, workerDeps{
			dial: client.DialContext,
			newWorker: func(conn client.Client, queue string, opts worker.Options) agentWorker {
				return worker.New(conn, queue, opts)
			},
			checksum: worker.SetBinaryChecksum,
			serve:    httpapi.Serve,
			runner:   workloads.RunMain,
			view:     workloads.View,
			wait:     here.Wait,
		})
	}
}

func run(ctx context.Context, log *slog.Logger, cfg config.Config, deps workerDeps) error {
	log = log.With("service", "worker", "source", cfg.Source)

	if cfg.WorkerName == "" {
		err := deps.serve(ctx, log, cfg.Port)
		if err != nil {
			return fmt.Errorf("worker: %w", err)
		}

		return nil
	}

	return runNamed(ctx, log.With("worker", cfg.WorkerName), cfg, deps)
}

func runNamed(
	ctx context.Context, log *slog.Logger, cfg config.Config, deps workerDeps,
) error {
	deps.checksum(cmp.Or(cfg.Version, "dev"))

	conn, err := deps.dial(ctx,
		temporalworker.ClientOptions(log, cfg.TemporalAddress, cfg.TemporalNamespace))
	if err != nil {
		return fmt.Errorf("worker: dial Temporal: %w", err)
	}
	defer conn.Close()

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	fatal := make(chan error, 1)

	wait := func(waitCtx context.Context) error {
		return deps.wait(waitCtx, log.Info, cfg.WorkerName)
	}

	opts, err := temporalworker.AgentWorkerOptions(fatal, cancelServe, wait)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	queue := workflow.WorkerQueue(cfg.WorkerName)
	poller := deps.newWorker(conn, queue, opts)
	registerAgent(poller, log, cfg.WorkerName, deps)

	err = poller.Start()
	if err != nil {
		return fmt.Errorf("worker: start Temporal worker: %w", err)
	}
	defer poller.Stop()

	log.InfoContext(ctx, "polling Temporal", "task_queue", queue)

	serveErr := deps.serve(serveCtx, log, cfg.Port)

	var fatalErr error

	select {
	case fatalErr = <-fatal:
	default:
	}

	err = errors.Join(serveErr, fatalErr)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	return nil
}

func registerAgent(poller agentWorker, log *slog.Logger, name string, deps workerDeps) {
	agent := app.Agent{Run: deps.runner, Log: log}

	poller.RegisterWorkflow(workflow.AgentLauncher)
	poller.RegisterActivity(&activities.AgentHarness{
		Worker: name, Run: agent.Launch, View: deps.view, Log: log, Beat: 0,
	})
}
