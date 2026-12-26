// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/bootstrap/localworkload"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Match the activity's 10s heartbeat interval, well below its 60s timeout.
const agentHeartbeatThrottle = 10 * time.Second

type agentWorker interface {
	RegisterWorkflow(wf any)
	RegisterActivity(act any)
	Start() error
	Stop()
}

type workerDeps struct {
	supported func() error
	dial      func(context.Context, client.Options) (client.Client, error)
	newWorker func(client.Client, string, worker.Options) agentWorker
	checksum  func(string)
	serve     func(context.Context, *slog.Logger, uint16) error
	runner    app.RunMain
	view      func(context.Context, string) (workload.LocalView, error)
}

// Run starts the worker with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	var local localworkload.Workloads

	return run(ctx, log, cfg, workerDeps{
		supported: localworkload.CheckSupported,
		dial:      client.DialContext,
		newWorker: func(conn client.Client, queue string, opts worker.Options) agentWorker {
			return worker.New(conn, queue, opts)
		},
		checksum: worker.SetBinaryChecksum,
		serve:    httpapi.Serve,
		runner:   local.RunMain,
		view:     local.View,
	})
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
	err := deps.supported()
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	deps.checksum(cmp.Or(cfg.Version, "dev"))

	var dialOpts client.Options

	dialOpts.HostPort, dialOpts.Namespace = cfg.TemporalAddress, cfg.TemporalNamespace

	conn, err := deps.dial(ctx, dialOpts)
	if err != nil {
		return fmt.Errorf("worker: dial Temporal: %w", err)
	}
	defer conn.Close()

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	fatal := make(chan error, 1)

	opts := AgentWorkerOptions(fatal, cancelServe)
	queue := workflow.WorkerQueue(cfg.WorkerName)
	poller := startAgentPoller(conn, queue, opts, log, cfg.WorkerName, deps)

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

// AgentWorkerOptions returns the options of a named worker, which runs one
// launch at a time. A fatal error goes to fatal and calls cancel.
func AgentWorkerOptions(fatal chan<- error, cancel context.CancelFunc) worker.Options {
	var opts worker.Options

	// A Mac has the memory for one virtual machine. Other launches stay queued.
	opts.MaxConcurrentActivityExecutionSize = 1
	opts.MaxHeartbeatThrottleInterval = agentHeartbeatThrottle
	opts.OnFatalError = func(err error) {
		select {
		case fatal <- err:
		default:
		}

		cancel()
	}

	return opts
}

//nolint:ireturn // Matches worker.New.
func startAgentPoller(
	conn client.Client, queue string, opts worker.Options,
	log *slog.Logger, name string, deps workerDeps,
) agentWorker {
	agent := app.Agent{Run: deps.runner, Log: log}
	harness := &activities.AgentHarness{
		Worker: name, Run: agent.Launch, View: deps.view, Log: log, Beat: 0,
	}

	poller := deps.newWorker(conn, queue, opts)
	poller.RegisterWorkflow(workflow.AgentLauncher)
	poller.RegisterActivity(harness)

	return poller
}
