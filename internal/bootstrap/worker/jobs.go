// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

// The SDK stops waiting for jobs after this and leaves them running, so it must
// never come first. Drain decides instead.
const sdkWait = 24 * time.Hour

var errStuck = errors.New("a job ignored its cancel; exiting with it running")

// jobs is what a worker runs and how long a stop waits for it.
type jobs struct {
	limit, unwind time.Duration // The time to finish, then to end once canceled.
	register      func(worker.Worker)
}

// start takes jobs from the compute queue until the returned drain is called.
// Drain returns after the last job has ended and reported its result, or with
// errStuck when a job ignored its cancel. Ending the process then ends the job.
func (j jobs) start(ctx context.Context, log *slog.Logger, api client.Client) (func() error, error) {
	// A stop must not cancel the jobs, which only drain does, after the limit.
	running, cancel := context.WithCancelCause(context.WithoutCancel(ctx))

	var options worker.Options

	options.DisableWorkflowWorker = true
	options.BackgroundActivityContext = running
	options.WorkerStopTimeout = sdkWait
	compute := worker.New(api, "compute", options)
	j.register(compute)

	err := compute.Start()
	if err != nil {
		cancel(nil)

		return nil, fmt.Errorf("start compute worker: %w", err)
	}

	return func() error {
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

		defer cancel(nil)

		select {
		case <-stopped:
			return nil
		case <-time.After(j.limit + j.unwind):
			return errStuck
		}
	}, nil
}
