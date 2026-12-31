// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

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

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// interval is the shortest time from one report to the next, and between two checks
// for the identity.
const interval = 10 * time.Second

var errReportReplaced = errors.New("worker report was replaced")

// Why a worker isn't ready: its computer takes no launches, or a workload has its slot.
const (
	takesNoLaunches    = "TakesNoLaunchesYet"
	legacyWorkloadBusy = "LegacyWorkloadBusy"
)

// macOS is what a report calls the system that a release calls darwin.
const macOS = "macos"

// overhead is what each workload takes besides its guest's memory. It's the
// placeholder of the scheduling design, and nobody has measured it.
const overhead = 512 << 20

// Identity belongs to this run until the worker calls Close.
type Identity struct {
	ID  string
	Run int64
	// Renew changes ID and Run to a new ID with run 1, and saves both before it
	// returns. After an error, they're as before.
	Renew func() error
	Close func() error
}

// Open waits for exclusive use of the worker's identity and saves the next run.
type Open func(context.Context) (*Identity, error)

// Sender sends one report to the server. It returns soon after ctx ends.
type Sender interface {
	Report(ctx context.Context, report workloads.Report) (workloads.Answer, error)
}

// WorkerServer is the server port used by a named worker for its instances.
type WorkerServer interface {
	Sender
	Instances
	Ends
}

// Computer measures the computer that the worker runs on.
type Computer interface {
	// TotalMemory returns the computer's memory in bytes.
	TotalMemory() (uint64, error)
}

// Reporter describes a named worker that reports to its server.
type Reporter struct {
	Name, Version, Platform string
	Reserve                 workloads.WorkerResources // What the computer's owner keeps.
	Open                    Open
	Computer                Computer
	Hypervisor              Hypervisor
	Faults                  WorkerFaults
	Sender                  Sender
	Folders                 Folders
	Ends                    Ends
	// Busy says, at each report of a worker that takes launches, whether a workload has
	// its slot.
	Busy func(context.Context) bool

	//exhaustruct:optional
	Instances Instances
	//exhaustruct:optional
	Gate *Gate

	//exhaustruct:optional
	taken *taken
	// self names this worker and its run, also while the server doesn't know them.
	//exhaustruct:optional
	self *atomic.Pointer[workloads.Claim]
	// adopted has the folders whose supervisor listens to this run.
	//exhaustruct:optional
	adopted *marks
}

// Run gets the worker's identity, reports until ctx ends, and then closes the
// identity. No error of a report stops it.
func (r Reporter) Run(ctx context.Context, log *slog.Logger) {
	identity := r.acquire(ctx, log, r.Open)
	if identity == nil {
		return
	}

	// The last report has returned by then. Close only gives up the lock.
	defer func() { _ = identity.Close() }()

	// The work on the folders waits for the first report.
	r.taken = new(taken)
	r.self, r.adopted = new(atomic.Pointer[workloads.Claim]), new(marks)
	r.identify(identity)
	// Supervisors that still run hear of this run right away.
	r.adoptAll(ctx, log)

	var (
		reported = make(chan struct{})
		claim    atomic.Pointer[workloads.Claim]
		group    sync.WaitGroup
	)

	group.Go(func() { r.deliver(ctx, log, reported, claim.Load) })

	r.send(ctx, log, identity, &claim, sync.OnceFunc(func() { close(reported) }))
	group.Wait()
}

// acquire checks for recovery every ten seconds, independently of launches.
// It returns nil if the worker stops before it has its identity.
func (r Reporter) acquire(ctx context.Context, log *slog.Logger, open Open) *Identity {
	identity, err := open(ctx)
	failure := IdentityFault{Resolved: false, Since: time.Now(), Tries: 1, LastError: ""}

	for ctx.Err() == nil && err != nil {
		if failure.Tries == 1 || failure.LastError != err.Error() {
			failure.LastError = err.Error()
			r.Faults.WorkerIdentity(ctx, log, failure)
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
		failure.Resolved = true
		r.Faults.WorkerIdentity(ctx, log, failure)
	}

	return identity
}

// describe returns what every report of this run says.
func (r Reporter) describe(identity *Identity) workloads.Report {
	var report workloads.Report

	report.ID, report.Run = identity.ID, identity.Run
	report.Name, report.Version = r.Name, r.Version
	report.Capacity.CPUs, report.Capacity.Workloads = runtime.NumCPU(), 1
	report.OverheadMemoryBytes = overhead
	report.OS, report.Architecture, _ = strings.Cut(r.Platform, "_")

	if report.OS == "darwin" {
		report.OS = macOS
	}

	report.Hypervisor = r.Hypervisor.Name()

	return report
}

// send has one report open at a time. A removed worker gets a new ID, and reports it
// as [answers.next] says.
func (r Reporter) send(
	ctx context.Context, log *slog.Logger, identity *Identity,
	claim *atomic.Pointer[workloads.Claim], reported func(),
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

		removed := errors.Is(err, workloads.ErrRemoved)
		next := last.next(ctx, log, began, err)
		claimAs(claim, report, err)

		if removed {
			r.taken.offer(nil)
			r.taken.hold(true)
			log.WarnContext(ctx, "the server removed this worker, so it registers with a new ID",
				"id", identity.ID)

			if !r.renew(ctx, log, identity) {
				return
			}

			r.identify(identity)
			report = r.describe(identity)
		}

		select {
		case <-ctx.Done():
		case <-time.After(time.Until(next)):
		}
	}
}

// claimAs says who the worker is to the server after a report with the outcome
// err: the server takes messages about instances only of the run that it has saved.
func claimAs(claim *atomic.Pointer[workloads.Claim], report workloads.Report, err error) {
	switch {
	case errors.Is(err, workloads.ErrRemoved) || errors.Is(err, errReportReplaced):
		claim.Store(nil)
	case err == nil:
		var sender workloads.Claim

		sender.WorkerID, sender.Run = report.ID, report.Run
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
	if errors.Is(err, workloads.ErrRemoved) {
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
func (r Reporter) renew(ctx context.Context, log *slog.Logger, identity *Identity) bool {
	return r.acquire(ctx, log, func(context.Context) (*Identity, error) {
		err := identity.Renew()
		if err != nil {
			return nil, err
		}

		return identity, nil
	}) != nil
}

// attempt measures the computer, reads the folders and sends the next report.
// Without a measurement, it sends none, so that the server never gets invented
// room. It returns why the list of instances isn't complete. The control number of
// the answer stays in report, stored before the folders are read for the next one.
func (r Reporter) attempt(
	ctx context.Context,
	log *slog.Logger,
	report *workloads.Report,
) ([]error, error) {
	total, err := r.Computer.TotalMemory()
	if err != nil {
		return nil, fmt.Errorf("read the total memory: %w", err)
	}

	// Read preparations before the folders, so a preparation that just got
	// its folder stays in the report.
	preparing := r.taken.entries()
	found := r.Folders.Scan(ctx)
	report.Instances, report.Complete = entries(found)
	report.Instances = merge(report.Instances, preparing)
	report.NotReadyReason = r.notReady(ctx, report.Complete)
	report.Capacity.MemoryBytes = int64(min(total, math.MaxInt64))
	report.Allocatable = report.Capacity.Less(r.Reserve)
	// Also after an error, because the server may have saved the report.
	report.Sequence++

	answer, err := r.Sender.Report(ctx, *report)
	switch {
	case err != nil:
	case answer.Replaced:
		r.taken.offer(nil)
		r.taken.hold(true)

		err = errReportReplaced
	default:
		err = r.acknowledge(ctx, log, report, answer)
	}

	return found.Unread, errors.Join(err)
}

// acknowledge repeats a control number only after its stops are durable.
func (r Reporter) acknowledge(
	ctx context.Context, log *slog.Logger, report *workloads.Report, answer workloads.Answer,
) error {
	if len(answer.Stops) > 0 {
		r.taken.hold(true)
	}

	err := r.heed(ctx, log, answer.Stops)
	r.taken.offer(answer.Reserved)

	if err != nil {
		return fmt.Errorf("store stops from worker report: %w", err)
	}

	r.taken.hold(false)

	if answer.Control > 0 {
		report.Control = &answer.Control
	}

	return nil
}

// notReady says why the worker takes no instance now, or nothing.
func (r Reporter) notReady(ctx context.Context, complete bool) string {
	switch {
	case !complete:
		return foldersUnread
	case !r.Hypervisor.RunsWorkloads():
		return takesNoLaunches // Busy or not.
	case r.Busy != nil && r.Busy(ctx):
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
	case errors.Is(err, workloads.ErrNameInUse):
		log.WarnContext(ctx, "another worker has this name. Restart with a different --name, "+
			"or if that worker is gone for good, run: afakt worker remove NAME")
	default:
		log.WarnContext(ctx, "worker report failed", "error", err)
	}
}
