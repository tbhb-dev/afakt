// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package temporalworker runs the server's own Temporal worker, which has every
// workflow of the server, on a task queue of its own.
package temporalworker

import (
	"cmp"
	"context"
	"fmt"
	"sync"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

// Queue is the task queue of the server's own worker.
const Queue = "afakt-server"

// How long a stop waits for the activities, which it has canceled by then, to return.
const stopLimit = 10 * time.Second

// Registry takes what a worker runs.
type Registry interface {
	RegisterWorkflow(wf any)
	RegisterActivity(act any)
}

// Worker is the server's worker. Register on it, start it, and then run it. It's a
// [worker.Registry], which is what a module's RegisterTemporal takes.
type Worker struct {
	worker.Registry

	sdk worker.Worker
	// cancel ends the context of every running activity.
	cancel context.CancelFunc
	fatal  chan error
	stop   func()
}

// New returns a worker of [Queue] on conn, which names its build by version. It has
// the slot limits of Temporal's library.
func New(conn client.Client, version string) *Worker {
	// Without a name, the worker reads and hashes the whole program to make one.
	worker.SetBinaryChecksum(cmp.Or(version, "dev"))

	activities, cancel := context.WithCancel(context.Background())
	made := &Worker{
		Registry: nil, sdk: nil, cancel: cancel, fatal: make(chan error, 1), stop: nil,
	}

	var options worker.Options

	options.BackgroundActivityContext, options.WorkerStopTimeout = activities, stopLimit
	options.OnFatalError = made.fail

	made.sdk = worker.New(conn, Queue, options)
	made.Registry = made.sdk
	made.stop = sync.OnceFunc(func() {
		made.cancel()
		made.sdk.Stop()
	})

	return made
}

// Start takes work from the queue until [Worker.Stop].
func (w *Worker) Start() error {
	err := w.sdk.Start()
	if err != nil {
		w.Stop() // A part of the worker can have started.

		return fmt.Errorf("start Temporal worker: %w", err)
	}

	return nil
}

// Run waits until ctx ends or Temporal stops the worker for good, and then stops it.
func (w *Worker) Run(ctx context.Context) error {
	defer w.Stop()

	select {
	case <-ctx.Done():
		return nil
	case err := <-w.fatal:
		return fmt.Errorf("the Temporal worker failed: %w", err)
	}
}

// Stop cancels the running activities and waits for them to return. A later call does
// nothing.
func (w *Worker) Stop() { w.stop() }

// fail keeps the first error that ends the worker, for [Worker.Run].
func (w *Worker) fail(err error) {
	select {
	case w.fatal <- err:
	default:
	}
}
