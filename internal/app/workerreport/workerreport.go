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
	"sync"
	"sync/atomic"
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
	ID  string
	Run int
	// Renew changes ID and Run to a new ID with run 1, and saves both before it
	// returns. After an error, they're as before.
	Renew func() error
	Close func() error
}

// Open waits for exclusive use of the worker's identity and saves the next run.
type Open func(context.Context) (*Identity, error)

// Sender sends one report to the server. It returns soon after ctx ends.
type Sender interface {
	Report(ctx context.Context, report worker.Report) (worker.Answer, error)
}

// Host measures the computer that the worker runs on.
type Host interface {
	// TotalMemory returns the computer's memory in bytes.
	TotalMemory() (uint64, error)
}

// Room is the worker's one slot, which the starts from the server share with its
// launches.
type Room interface {
	// Free says whether no launch has the slot.
	Free(ctx context.Context) bool
	// Reserve runs record unless a launch has the slot, and says whether it ran it.
	Reserve(record func() error) (bool, error)
}

// Reporter describes a named worker that reports to its server.
type Reporter struct {
	Name, Version, Platform string
	Reserve                 worker.Resources // What the computer's owner keeps.
	Open                    Open
	Host                    Host
	Sender                  Sender
	Folders                 Folders
	Ends                    Ends
	// Busy says, at each report of a worker on a Mac, whether a workload has its slot.
	Busy func(context.Context) bool
	// Starts has what a worker asks about a reservation. Without it, the worker
	// takes none.
	//exhaustruct:optional
	Starts Starts
	// Room is the worker's one slot.
	//exhaustruct:optional
	Room Room

	//exhaustruct:optional
	taken *taken // What Run keeps of the reservations.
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

	// The work on the folders waits for the first report.
	r.taken = new(taken)

	var (
		reported = make(chan struct{})
		claim    atomic.Pointer[worker.Claim]
		group    sync.WaitGroup
	)

	group.Go(func() { r.deliver(ctx, log, reported, claim.Load) })

	r.send(ctx, log, identity, &claim, sync.OnceFunc(func() { close(reported) }))
	group.Wait()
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
		if report.Architecture == "amd64" {
			report.Hypervisor = "cloud-hypervisor"
		}
	}

	return report
}

// send has one report open at a time. A removed worker gets a new ID, and reports it
// as [answers.next] says.
func (r Reporter) send(
	ctx context.Context, log *slog.Logger, identity *Identity,
	claim *atomic.Pointer[worker.Claim], reported func(),
) {
	var (
		last   answers
		unread string
	)

	report := r.describe(identity)

	for ctx.Err() == nil {
		began := time.Now()
		missed, err := r.attempt(ctx, log, &report)

		sayUnread(ctx, log, &unread, missed)
		reported()

		if ctx.Err() != nil {
			return
		}

		removed := errors.Is(err, worker.ErrRemoved)
		next := last.next(ctx, log, began, err)
		claimAs(claim, report, err)

		if removed {
			log.WarnContext(ctx, "the server removed this worker, so it registers with a new ID",
				"id", identity.ID)

			if !renew(ctx, log, identity) {
				return
			}

			report = r.describe(identity)
		}

		select {
		case <-ctx.Done():
		case <-time.After(time.Until(next)):
		}
	}
}

// claimAs says who the worker is to the server after a report with the outcome
// err: the server takes messages about starts only of the run that it has saved.
func claimAs(claim *atomic.Pointer[worker.Claim], report worker.Report, err error) {
	switch {
	case errors.Is(err, worker.ErrRemoved):
		claim.Store(nil)
	case err == nil:
		var sender worker.Claim

		sender.WorkerID, sender.Run = report.ID, uint64(max(report.Run, 0))
		claim.Store(&sender)
	}
}

// answers is what the answers so far say about the log and the pace.
type answers struct {
	said     *string // The error of the last line, or "" for an accepted report.
	removals int     // The answers in a row that said the server removed the worker.
}

// next returns when the report after one that began at began may start: after an
// accepted one, ten seconds after it did at the soonest, and after a failed one ten
// seconds after it ended. After a removal it's at once, but no second time in a row.
// The log gets a line only when the outcome changes.
func (a *answers) next(
	ctx context.Context, log *slog.Logger, began time.Time, err error,
) time.Time {
	if errors.Is(err, worker.ErrRemoved) {
		a.said, a.removals = nil, a.removals+1
		if a.removals == 1 {
			return began
		}

		return began.Add(interval)
	}

	next, outcome := began.Add(interval), ""
	if err != nil {
		next, outcome = time.Now().Add(interval), err.Error()
	} else {
		a.removals = 0
	}

	if a.said == nil || *a.said != outcome {
		a.said = &outcome

		note(ctx, log, err)
	}

	return next
}

// renew saves a new ID, and tries again every ten seconds until it has. It's false if
// the worker stops first, and no report has an ID that isn't saved.
func renew(ctx context.Context, log *slog.Logger, identity *Identity) bool {
	return acquire(ctx, log, func(context.Context) (*Identity, error) {
		err := identity.Renew()
		if err != nil {
			return nil, err
		}

		return identity, nil
	}) != nil
}

// attempt measures the computer, reads the folders and sends the next report.
// Without a measurement, it sends none, so that the server never gets invented
// room. It returns why the list of starts isn't complete. The control number of
// the answer stays in report, stored before the folders are read for the next one.
func (r Reporter) attempt(
	ctx context.Context, log *slog.Logger, report *worker.Report,
) ([]error, error) {
	total, err := r.Host.TotalMemory()
	if err != nil {
		return nil, fmt.Errorf("read the total memory: %w", err)
	}

	// Before the folders, so that a preparation that just got its folder isn't
	// left out.
	preparations := r.taken.entries()
	found := r.Folders.Scan(ctx)
	report.Starts, report.Complete = entries(found)
	report.Starts = merge(report.Starts, preparations)
	report.NotReadyReason = r.notReady(ctx, report.OS, report.Complete)
	report.Capacity.MemoryBytes = int64(min(total, math.MaxInt64))
	report.Allocatable = report.Capacity.Less(r.Reserve)
	// Also after an error, because the server may have saved the report.
	report.Sequence++

	answer, err := r.Sender.Report(ctx, *report)
	if err == nil {
		r.acknowledge(ctx, log, report, answer)
	}

	return found.Unread, errors.Join(err)
}

// acknowledge stores what an answer asks for, and then takes its number for the
// next report. Without the store, the server sends the same again.
func (r Reporter) acknowledge(
	ctx context.Context, log *slog.Logger, report *worker.Report, answer worker.Answer,
) {
	// Nothing boots from here on, until the stops of this answer are stored.
	if len(answer.Stops) > 0 {
		r.taken.hold(true)
	}

	err := r.heed(ctx, log, answer.Stops)

	r.taken.offer(answer.Reserved)

	switch {
	case err != nil:
		log.WarnContext(ctx, "stops not stored, so the server sends them again", "error", err)
	// A report that a newer one replaced has an answer without a number.
	case answer.Control > 0:
		r.taken.hold(false)

		report.Control = &answer.Control
	}
}

// notReady says why a worker on system takes no start now, or nothing.
func (r Reporter) notReady(ctx context.Context, system string, complete bool) string {
	switch {
	case !complete:
		return foldersUnread
	case system == "linux":
		return takesNoLaunches // A worker on Linux takes no launches, busy or not.
	case system == macOS && r.Busy(ctx):
		return legacyWorkloadBusy
	default:
		return ""
	}
}

// note logs the outcome of a report.
func note(ctx context.Context, log *slog.Logger, err error) {
	switch {
	case err == nil:
		log.InfoContext(ctx, "server acknowledged worker report")
	case errors.Is(err, worker.ErrNameInUse):
		log.WarnContext(ctx, "another worker has this name. Restart with a different --name, "+
			"or if that worker is gone for good, run: afakt worker remove NAME")
	default:
		log.WarnContext(ctx, "worker report failed", "error", err)
	}
}
