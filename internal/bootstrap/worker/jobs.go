// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

// The SDK stops waiting for jobs after this and leaves them running, so it must
// never come first. Drain decides instead.
const sdkWait = 24 * time.Hour

// jobs is what a worker runs and how long a stop waits for it.
type jobs struct {
	limit, unwind time.Duration // The time to finish, then to end once canceled.
	register      func(worker.Worker)
	abandon       func() // Ends the process when a job ignores its cancel.
}

// start takes jobs from the compute queue until the returned drain is called.
// Drain returns after the last job has ended and reported its result.
func (j jobs) start(ctx context.Context, log *slog.Logger, conn client.Client) (func(), error) {
	// A stop must not cancel the jobs, which only drain does, after the limit.
	running, cancel := context.WithCancelCause(context.WithoutCancel(ctx))

	var options worker.Options

	options.DisableWorkflowWorker = true
	options.BackgroundActivityContext = running
	options.WorkerStopTimeout = sdkWait
	compute := worker.New(conn, "compute", options)
	j.register(compute)

	err := compute.Start()
	if err != nil {
		cancel(nil)

		return nil, fmt.Errorf("start compute worker: %w", err)
	}

	return func() {
		log.Info("stopping: taking no new jobs", "limit", j.limit.String())

		// This cause makes a canceled job a failure, which Temporal retries,
		// and not a cancellation, which it doesn't.
		timer := time.AfterFunc(j.limit, func() { cancel(worker.ErrWorkerShutdown) })
		defer timer.Stop()

		stopped := make(chan struct{})

		go func() {
			compute.Stop()
			close(stopped)
		}()

		select {
		case <-stopped:
		case <-time.After(j.limit + j.unwind):
			log.Error("a job ignored its cancel; exiting with it running")
			j.abandon()
		}

		cancel(nil)
	}, nil
}
