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
)

// ErrWorkerNoLaunches means that a named worker reports to its server, but takes
// no launches.
var ErrWorkerNoLaunches = errors.New("named workers on Linux report, but take no launches yet")

// Registry takes what a poller runs.
type Registry interface {
	RegisterWorkflow(wf any)
	RegisterActivity(act any)
}

// Work is what a named worker takes from one task queue. Its caller says what that is.
type Work struct {
	Queue    string
	Register func(Registry)
}

// Options describe a named worker and the Temporal that it polls.
type Options struct {
	Name, Version      string
	Address, Namespace string

	Gate Gate
	Work Work
	Log  *slog.Logger
}

// Run takes work from Temporal until serve returns, and the context of serve also ends
// with a fatal error. It dials only once the gate finds the slot free, and serve runs
// meanwhile. If the gate says that the worker takes no launches, Run only calls serve,
// and never reaches Temporal.
func Run(ctx context.Context, opts Options, serve func(context.Context) error) error {
	return run(ctx, opts, serve, sdk{
		dial: client.DialContext,
		newPoller: func(conn client.Client, queue string, opts worker.Options) poller {
			return worker.New(conn, queue, opts)
		},
		checksum: worker.SetBinaryChecksum,
	})
}

type poller interface {
	Registry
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
	ctx context.Context, opts Options, serve func(context.Context) error, temporal sdk,
) error {
	err := opts.Gate.Open(ctx)
	if errors.Is(err, ErrWorkerNoLaunches) {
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

	serving, stopServing := context.WithCancel(ctx)
	defer stopServing()
	// The poller stops only once serve has returned, so that the last report is out first.
	polling, stopPolling := context.WithCancel(context.WithoutCancel(ctx))
	defer stopPolling()

	polled := make(chan error, 1)

	go func() {
		polled <- poll(polling, opts, temporal, stopServing)
	}()

	served := serve(serving)

	stopPolling()

	err = errors.Join(served, <-polled)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}

	return nil
}

// poll waits for the slot, and then takes work until ctx ends. An error that keeps the
// worker from taking work calls fail.
func poll(ctx context.Context, opts Options, temporal sdk, fail context.CancelFunc) (err error) {
	// Only the end of ctx ends the wait without a free slot, which is how a worker stops.
	if opts.Gate.Wait(ctx) != nil {
		return nil
	}

	defer func() {
		if err != nil {
			fail()
		}
	}()

	var dialOpts client.Options

	dialOpts.HostPort, dialOpts.Namespace = opts.Address, opts.Namespace
	// By default, Temporal's library writes text to standard output.
	dialOpts.Logger = sdklog.NewStructuredLogger(opts.Log)

	conn, err := temporal.dial(ctx, dialOpts)
	if err != nil {
		return fmt.Errorf("dial Temporal: %w", err)
	}
	defer conn.Close()

	fatal := make(chan error, 1)

	pollOpts, err := PollOptions(opts.Gate, func(fatalErr error) {
		select {
		case fatal <- fatalErr:
		default:
		}

		fail()
	})
	if err != nil {
		return err
	}

	polled := temporal.newPoller(conn, opts.Work.Queue, pollOpts)
	opts.Work.Register(polled)

	err = polled.Start()
	if err != nil {
		return fmt.Errorf("start Temporal worker: %w", err)
	}
	defer polled.Stop()

	opts.Log.InfoContext(ctx, "polling Temporal", "task_queue", opts.Work.Queue)

	<-ctx.Done()

	select {
	case fatalErr := <-fatal:
		return fatalErr
	default:
		return nil
	}
}
