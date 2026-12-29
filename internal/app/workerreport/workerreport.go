// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workerreport gets the identity for one run of a worker.
package workerreport

import (
	"context"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/support/faults"
)

// Identity belongs to this run until the worker calls Close.
type Identity struct {
	ID    string
	Run   int
	Close func() error
}

// Open waits for exclusive use of the worker's identity and saves the next run.
type Open func(context.Context) (*Identity, error)

// Acquire checks for recovery every ten seconds, independently of launches.
// It returns nil if the worker stops before it has its identity.
func Acquire(ctx context.Context, log *slog.Logger, open Open) *Identity {
	const interval = 10 * time.Second

	identity, err := open(ctx)
	failure := faults.Report{
		Fault: faults.WorkerIdentityUnavailable, Subject: "worker.json", State: faults.Unresolved,
		Source: "open worker identity", Since: time.Now(), Tries: 1, LastError: "",
	}

	for ctx.Err() == nil && err != nil {
		if failure.Tries == 1 || failure.LastError != err.Error() {
			failure.LastError = err.Error()
			faults.LogReporter{Log: log}.Report(ctx, failure)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval):
			failure.Tries++
			identity, err = open(ctx)
		}
	}

	if identity == nil {
		return nil
	}

	log = log.With("id", identity.ID, "run", identity.Run)
	if failure.Tries == 1 {
		log.InfoContext(ctx, "worker identity")
	} else {
		failure.State = faults.Ended
		faults.LogReporter{Log: log}.Report(ctx, failure)
	}

	return identity
}
