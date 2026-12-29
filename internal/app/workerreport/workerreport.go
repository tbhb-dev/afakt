// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workerreport keeps the server's record of a named worker current.
package workerreport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"runtime"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// interval is the shortest time from one report to the next, and between two checks
// for the identity.
const interval = 10 * time.Second

// Why a worker isn't ready: on Linux, it takes no launches, and on a Mac, a workload has
// its slot.
const (
	takesNoLaunches    = "TakesNoLaunchesYet"
	legacyWorkloadBusy = "LegacyWorkloadBusy"
)

// macOS is how a report names the one system whose workers take launches.
const macOS = "macos"

// overhead is what each workload takes besides its guest's memory. It's the
// placeholder of the scheduling design, and nobody has measured it.
const overhead = 512 << 20

// Identity belongs to this run until the worker calls Close.
type Identity struct {
	ID    string
	Run   int
	Close func() error
}

// Open waits for exclusive use of the worker's identity and saves the next run.
type Open func(context.Context) (*Identity, error)

// Sender sends one report to the server. It returns soon after ctx ends.
type Sender interface {
	Report(ctx context.Context, report worker.Report) error
}

// Host measures the computer that the worker runs on.
type Host interface {
	// TotalMemory returns the computer's memory in bytes.
	TotalMemory() (uint64, error)
}

// Reporter describes a named worker that reports to its server.
type Reporter struct {
	Name, Version, Platform string
	Reserve                 worker.Resources // What the computer's owner keeps.
	Open                    Open
	Host                    Host
	Sender                  Sender
	// Busy says, at each report of a worker on a Mac, whether a workload has its slot.
	Busy func(context.Context) bool
}

// Run gets the worker's identity, reports until ctx ends, and then closes the
// identity. No error of a report stops it.
func (r Reporter) Run(ctx context.Context, log *slog.Logger) {
	identity := acquire(ctx, log, r.Open)
	if identity == nil {
		return
	}

	// The last report has returned by then. Close only gives up the lock.
	defer func() { _ = identity.Close() }()

	r.send(ctx, log, r.describe(identity))
}

// acquire checks for recovery every ten seconds, independently of launches.
// It returns nil if the worker stops before it has its identity.
func acquire(ctx context.Context, log *slog.Logger, open Open) *Identity {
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

// describe returns what every report of this run says.
func (r Reporter) describe(identity *Identity) worker.Report {
	var report worker.Report

	report.ID, report.Run = identity.ID, identity.Run
	report.Name, report.Version = r.Name, r.Version
	report.Capacity.CPUs, report.Capacity.Workloads = runtime.NumCPU(), 1
	report.OverheadMemoryBytes = overhead
	report.OS, report.Architecture, _ = strings.Cut(r.Platform, "_")

	switch report.OS {
	case "darwin":
		report.OS, report.Hypervisor = macOS, "vz"
	case "linux":
		report.NotReadyReason = takesNoLaunches

		if report.Architecture == "amd64" {
			report.Hypervisor = "cloud-hypervisor"
		}
	}

	return report
}

// send has one report open at a time. After an accepted one, the next starts ten
// seconds after it did at the soonest, and after a failed one ten seconds after it
// ended. The log gets a line only when the outcome changes.
func (r Reporter) send(ctx context.Context, log *slog.Logger, report worker.Report) {
	var said *string // The error of the last line, or "" for an accepted report.

	for ctx.Err() == nil {
		next := time.Now().Add(interval)
		err := r.attempt(ctx, &report)

		if ctx.Err() != nil {
			return
		}

		outcome := ""
		if err != nil {
			outcome, next = err.Error(), time.Now().Add(interval)
		}

		if said == nil || *said != outcome {
			said = &outcome

			note(ctx, log, err)
		}

		select {
		case <-ctx.Done():
		case <-time.After(time.Until(next)):
		}
	}
}

// attempt measures the computer and sends the next report. Without a
// measurement, it sends none, so that the server never gets invented room.
func (r Reporter) attempt(ctx context.Context, report *worker.Report) error {
	total, err := r.Host.TotalMemory()
	if err != nil {
		return fmt.Errorf("read the total memory: %w", err)
	}

	// A worker on Linux takes no launches, busy or not.
	if report.OS == macOS {
		report.NotReadyReason = ""
		if r.Busy(ctx) {
			report.NotReadyReason = legacyWorkloadBusy
		}
	}

	report.Capacity.MemoryBytes = int64(min(total, math.MaxInt64))
	report.Allocatable = report.Capacity.Less(r.Reserve)
	// Also after an error, because the server may have saved the report.
	report.Sequence++

	err = r.Sender.Report(ctx, *report)

	return errors.Join(err)
}

// note logs the outcome of a report.
func note(ctx context.Context, log *slog.Logger, err error) {
	switch {
	case err == nil:
		log.InfoContext(ctx, "server acknowledged worker report")
	case errors.Is(err, worker.ErrNameInUse):
		log.WarnContext(ctx, "another worker has this name. Restart with a different --name")
	default:
		log.WarnContext(ctx, "worker report failed", "error", err)
	}
}
