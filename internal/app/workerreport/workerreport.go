// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workerreport registers a named worker at startup.
package workerreport

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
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

// Startup describes the worker that has started polling for launches.
type Startup struct {
	Name, Version, Platform string
	Post                    func(context.Context, worker.Report) error
}

// Send reports once per run. A failed report doesn't stop launches.
func (s Startup) Send(ctx context.Context, log *slog.Logger, identity *Identity) {
	var report worker.Report

	report.ID, report.Run, report.Sequence = identity.ID, identity.Run, 1
	report.Name, report.Version = s.Name, s.Version
	report.OS, report.Architecture, _ = strings.Cut(s.Platform, "_")

	switch {
	case report.OS == "darwin":
		report.OS, report.Hypervisor = "macos", "vz"
	case s.Platform == "linux_amd64":
		report.Hypervisor = "cloud-hypervisor"
	}

	err := s.Post(ctx, report)
	switch {
	case ctx.Err() != nil:
		return
	case err == nil:
		log.InfoContext(ctx, "server acknowledged worker report")
	case errors.Is(err, worker.ErrNameInUse):
		log.WarnContext(ctx, "another worker has this name. Restart with a different --name")
	default:
		log.WarnContext(ctx, "worker report failed", "error", err)
	}
}
