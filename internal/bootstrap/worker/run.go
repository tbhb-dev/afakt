// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	sdklog "go.temporal.io/sdk/log"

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
	dial      func(context.Context, client.Options) (client.Client, error)
	newWorker func(client.Client, string, worker.Options) agentWorker
	checksum  func(string)
	serve     func(context.Context, *slog.Logger, uint16) error
	runner    app.RunMain
	view      func(context.Context, string) (workload.LocalView, error)
	wait      func(context.Context, func(string, ...any), string) error
}

// Run starts the worker with its resolved configuration.
func Run(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	var local localworkload.Workloads

	if cfg.WorkerName != "" {
		err := localworkload.WaitWorker(ctx, log.Info, cfg.WorkerName)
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
		runner:   local.RunMain,
		view:     local.View,
		wait:     localworkload.WaitWorker,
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
	deps.checksum(cmp.Or(cfg.Version, "dev"))

	var dialOpts client.Options

	dialOpts.HostPort, dialOpts.Namespace = cfg.TemporalAddress, cfg.TemporalNamespace
	dialOpts.Logger = sdklog.NewStructuredLogger(log) // The library writes plain text otherwise.

	conn, err := deps.dial(ctx, dialOpts)
	if err != nil {
		return fmt.Errorf("worker: dial Temporal: %w", err)
	}
	defer conn.Close()

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	fatal := make(chan error, 1)

	opts, err := AgentWorkerOptions(fatal, cancelServe, func(waitCtx context.Context) error {
		return deps.wait(waitCtx, log.Info, cfg.WorkerName)
	})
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

// AgentWorkerOptions returns the options of a named worker, which runs one
// launch at a time and calls wait after each launch finishes before polling for
// the next. A fatal error or slot wait failure goes to fatal and calls cancel.
func AgentWorkerOptions(
	fatal chan<- error, cancel context.CancelFunc, wait func(context.Context) error,
) (worker.Options, error) {
	var fixedOpts worker.FixedSizeTunerOptions

	defaults, err := worker.NewFixedSizeTuner(fixedOpts)
	if err != nil {
		var zero worker.Options

		return zero, fmt.Errorf("build worker tuner: %w", err)
	}

	onFatal := func(fatalErr error) {
		select {
		case fatal <- fatalErr:
		default:
		}

		cancel()
	}

	slot := new(workerSlotSupplier)
	slot.sem, slot.wait, slot.onFatal = make(chan struct{}, 1), wait, onFatal

	tuner, err := worker.NewCompositeTuner(worker.CompositeTunerOptions{
		WorkflowSlotSupplier:      defaults.GetWorkflowTaskSlotSupplier(),
		ActivitySlotSupplier:      slot,
		LocalActivitySlotSupplier: defaults.GetLocalActivitySlotSupplier(),
		NexusSlotSupplier:         defaults.GetNexusSlotSupplier(),

		SessionActivitySlotSupplier: slot,
	})
	if err != nil {
		var zero worker.Options

		return zero, fmt.Errorf("build worker tuner: %w", err)
	}

	var opts worker.Options

	// A Mac has the memory for one virtual machine. Other launches stay queued.
	opts.Tuner = tuner
	opts.DisableEagerActivities = true
	opts.MaxHeartbeatThrottleInterval = agentHeartbeatThrottle
	opts.OnFatalError = onFatal

	return opts, nil
}

// workerSlotSupplier hands out one activity slot at a time and waits for the
// worker's OS slot lock after each processed task before polling again.
type workerSlotSupplier struct {
	sem     chan struct{} // Buffer 1: empty means free, full means held.
	dirty   atomic.Bool   // Set after a processed task so the next reserve checks the lock.
	failed  atomic.Bool   // Stops other pollers from retrying wait after a fatal slot error.
	wait    func(context.Context) error
	onFatal func(error)
}

func (s *workerSlotSupplier) ReserveSlot(
	ctx context.Context, _ worker.SlotReservationInfo,
) (*worker.SlotPermit, error) {
	select {
	case <-ctx.Done():
		return nil, errors.Join(ctx.Err())
	case s.sem <- struct{}{}:
	}

	if s.failed.Load() {
		<-s.sem

		return nil, context.Canceled
	}

	if s.dirty.Load() {
		err := s.wait(ctx)
		if err != nil {
			s.failSlot(ctx, err)

			if ctx.Err() != nil {
				return nil, errors.Join(ctx.Err())
			}

			return nil, context.Canceled
		}

		s.dirty.Store(false)
	}

	return new(worker.SlotPermit), nil
}

// TryReserveSlot rejects eager activities so none bypass ReserveSlot.
func (*workerSlotSupplier) TryReserveSlot(worker.SlotReservationInfo) *worker.SlotPermit {
	return nil
}

func (s *workerSlotSupplier) MarkSlotUsed(worker.SlotMarkUsedInfo) { s.dirty.Store(true) }

func (s *workerSlotSupplier) ReleaseSlot(worker.SlotReleaseInfo) { <-s.sem }

func (*workerSlotSupplier) MaxSlots() int { return 1 }

func (s *workerSlotSupplier) failSlot(ctx context.Context, err error) {
	if ctx.Err() != nil {
		<-s.sem

		return
	}

	s.failed.Store(true)
	<-s.sem
	s.onFatal(err)
}

func registerAgent(poller agentWorker, log *slog.Logger, name string, deps workerDeps) {
	agent := app.Agent{Run: deps.runner, Log: log}

	poller.RegisterWorkflow(workflow.AgentLauncher)
	poller.RegisterActivity(&activities.AgentHarness{
		Worker: name, Run: agent.Launch, View: deps.view, Log: log, Beat: 0,
	})
}
