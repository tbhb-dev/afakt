// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalworker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"

	sdklog "go.temporal.io/sdk/log"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/workflow"
	"go.tbhb.dev/afakt/internal/workflow/activities"
)

// Slot is the place that a worker has for one workload at a time.
type Slot interface {
	// Wait returns once no workload of this worker is left.
	Wait(ctx context.Context, log func(string, ...any), worker string) error
}

// Options describe a named worker and the Temporal that it polls.
type Options struct {
	Name, Version      string
	Address, Namespace string

	Slot    Slot
	Harness *activities.AgentHarness
	Log     *slog.Logger // Gets each line after the first wait for the slot.
}

// Run waits for the slot, and then takes launches from Temporal until serve returns. The
// context of serve also ends with a fatal error of Temporal or of the slot. log gets only
// the lines of the first wait. If the slot says that the worker takes no launches, Run
// only calls serve, and never reaches Temporal.
func Run(
	ctx context.Context, log *slog.Logger, opts Options, serve func(context.Context) error,
) error {
	return run(ctx, log, opts, serve, sdk{
		dial: client.DialContext,
		newPoller: func(conn client.Client, queue string, opts worker.Options) poller {
			return worker.New(conn, queue, opts)
		},
		checksum: worker.SetBinaryChecksum,
	})
}

type poller interface {
	RegisterWorkflow(wf any)
	RegisterActivity(act any)
	Start() error
	Stop()
}

// sdk is what run calls in Temporal's SDK.
type sdk struct {
	dial      func(context.Context, client.Options) (client.Client, error)
	newPoller func(client.Client, string, worker.Options) poller
	checksum  func(string)
}

func run(
	ctx context.Context,
	log *slog.Logger,
	opts Options,
	serve func(context.Context) error,
	temporal sdk,
) error {
	err := opts.Slot.Wait(ctx, log.Info, opts.Name)
	if errors.Is(err, workload.ErrWorkerNoLaunches) {
		opts.Log.WarnContext(ctx, "the worker takes no launches", "error", err)

		err = serve(ctx)
		if err != nil {
			return fmt.Errorf("worker: %w", err)
		}

		return nil
	}

	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	temporal.checksum(cmp.Or(opts.Version, "dev"))

	var dialOpts client.Options

	dialOpts.HostPort, dialOpts.Namespace = opts.Address, opts.Namespace
	// By default, Temporal's library writes text to standard output.
	dialOpts.Logger = sdklog.NewStructuredLogger(opts.Log)

	conn, err := temporal.dial(ctx, dialOpts)
	if err != nil {
		return fmt.Errorf("worker: dial Temporal: %w", err)
	}
	defer conn.Close()

	err = poll(ctx, conn, opts, serve, temporal.newPoller)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	return nil
}

// poll takes launches until serve returns, and then waits for the one that still runs.
func poll(
	ctx context.Context, conn client.Client, opts Options, serve func(context.Context) error,
	newPoller func(client.Client, string, worker.Options) poller,
) error {
	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	fatal := make(chan error, 1)

	pollOpts, err := AgentWorkerOptions(fatal, cancelServe, func(ctx context.Context) error {
		return opts.Slot.Wait(ctx, opts.Log.Info, opts.Name)
	})
	if err != nil {
		return err
	}

	queue := workflow.WorkerQueue(opts.Name)
	launches := newPoller(conn, queue, pollOpts)
	launches.RegisterWorkflow(workflow.AgentLauncher)
	launches.RegisterActivity(opts.Harness)

	err = launches.Start()
	if err != nil {
		return fmt.Errorf("start Temporal worker: %w", err)
	}
	defer launches.Stop()

	opts.Log.InfoContext(ctx, "polling Temporal", "task_queue", queue)

	serveErr := serve(serveCtx)

	var fatalErr error

	select {
	case fatalErr = <-fatal:
	default:
	}

	return errors.Join(serveErr, fatalErr)
}
