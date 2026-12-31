// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults

import (
	"context"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
)

// WorkerIdentityUnavailable is a worker's durable identity that it can't read or save.
func WorkerIdentityUnavailable() faults.FailureMode {
	return faults.NewFailureMode("worker-identity-unavailable")
}

// ReportWorkerIdentity reports failure or recovery of the worker's identity.
func ReportWorkerIdentity(
	ctx context.Context,
	log *slog.Logger,
	resolved bool,
	since time.Time,
	tries int,
	lastError string,
) {
	state := faults.Unresolved
	if resolved {
		state = faults.Ended
	}

	faults.LogReporter{Log: log}.Report(ctx, faults.Report{
		Fault: WorkerIdentityUnavailable(), Subject: "worker.json", State: state,
		Since: since, Tries: tries, LastError: lastError, Source: "open worker identity",
	})
}
