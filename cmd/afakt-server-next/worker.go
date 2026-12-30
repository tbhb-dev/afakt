// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"cmp"
	"context"
	"fmt"
	"sync"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

// serverQueue is the task queue of the server's own worker.
const serverQueue = "afakt-server-next"

// How long a stop waits for the activities, which it has canceled by then, to return.
const stopLimit = 10 * time.Second

// serverWorker is the server's worker. Register on it, start it, and then run it. It's a
// [worker.Registry], which is what a module's RegisterTemporal takes.
type serverWorker struct {
	worker.Registry

	sdk worker.Worker
	// cancel ends the context of every running activity.
	cancel context.CancelFunc
	fatal  chan error
	stop   func()
}

// newServerWorker returns a worker of [serverQueue] on conn, which names its build by version. It has
// the slot limits of Temporal's library.
func newServerWorker(ctx context.Context, conn client.Client, version string) *serverWorker {
	// Without a name, the worker reads and hashes the whole program to make one.
	worker.SetBinaryChecksum(cmp.Or(version, "dev"))

	activities, cancel := context.WithCancel(context.WithoutCancel(ctx))
	made := &serverWorker{
		Registry: nil, sdk: nil, cancel: cancel, fatal: make(chan error, 1), stop: nil,
	}

	var options worker.Options

	options.BackgroundActivityContext, options.WorkerStopTimeout = activities, stopLimit
	options.OnFatalError = made.fail

	made.sdk = worker.New(conn, serverQueue, options)
	made.Registry = made.sdk
	made.stop = sync.OnceFunc(func() {
		made.cancel()
		made.sdk.Stop()
	})

	return made
}

// Start takes work from the queue until [serverWorker.Stop].
func (w *serverWorker) Start() error {
	err := w.sdk.Start()
	if err != nil {
		w.Stop() // A part of the worker can have started.

		return fmt.Errorf("start Temporal worker: %w", err)
	}

	return nil
}

// Run waits until ctx ends or Temporal stops the worker for good, and then stops it.
func (w *serverWorker) Run(ctx context.Context) error {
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
func (w *serverWorker) Stop() { w.stop() }

// fail keeps the first error that ends the worker, for [serverWorker.Run].
func (w *serverWorker) fail(err error) {
	select {
	case w.fatal <- err:
	default:
	}
}
