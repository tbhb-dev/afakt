// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"cmp"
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
// for the run.
const interval = 10 * time.Second

var (
	errReportReplaced = errors.New("worker report was replaced")
	// errRenewed means that a report was cut off, to open it again with the new
	// certificate.
	errRenewed = errors.New("the certificate was renewed")
)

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

// Identity belongs to this run until the worker calls Close. The worker's ID comes
// from its server.
type Identity struct {
	// Run counts the starts of the worker's program, and only ever grows.
	Run   int64
	Close func() error
}

// Open waits for exclusive use of the worker's folder and saves the next run.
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

// Reporter describes a worker that reports to its server.
type Reporter struct {
	Version, Platform string
	Reserve           workloads.WorkerResources // What the computer's owner keeps.
	Open              Open
	Computer          Computer
	Hypervisor        Hypervisor
	Faults            WorkerFaults
	// Serve runs report for each session with a server, one after the other, until
	// ctx ends. [Station.Serve] is it.
	Serve   func(ctx context.Context, report func(context.Context, Attachment))
	Sender  Sender
	Folders Folders
	Ends    Ends
	// Busy says, at each report of a worker that takes launches, whether a workload has
	// its slot.
	Busy func(context.Context) bool

	//exhaustruct:optional
	Instances Instances
	//exhaustruct:optional
	Gate *Gate
	// Interval is the shortest time from one report to the next. Zero means ten
	// seconds, and only a test sets another.
	//exhaustruct:optional
	Interval time.Duration

	//exhaustruct:optional
	taken *taken
	// run is that of the worker's program, which its stops name.
	//exhaustruct:optional
	run int64
	// self names this worker and its run, once a server has said its ID.
	//exhaustruct:optional
	self *atomic.Pointer[workloads.Claim]
	// adopted has the supervisors that listen to this run.
	//exhaustruct:optional
	adopted *marks
}

// Run gets the worker's run, does the work on the folders until ctx ends, reports
// while the worker has a server, and then closes the run. No error of a report stops
// it.
func (r Reporter) Run(ctx context.Context, log *slog.Logger) {
	identity := r.acquire(ctx, log, r.Open)
	if identity == nil {
		return
	}

	// The last report has returned by then. Close only gives up the lock.
	defer func() { _ = identity.Close() }()

	r.taken = new(taken)
	r.self, r.adopted = new(atomic.Pointer[workloads.Claim]), new(marks)
	r.run = identity.Run

	var (
		claim    atomic.Pointer[workloads.Claim]
		group    sync.WaitGroup
		sequence int // Of this run, over every session.
	)

	// The virtual machines and their limits don't wait for a server.
	group.Go(func() { r.deliver(ctx, log, claim.Load) })

	r.Serve(ctx, func(session context.Context, attached Attachment) {
		// Supervisors that still run hear of this run right away.
		r.adoptAll(session, log, attached.WorkerID, identity.Run)
		r.identify(attached.WorkerID, identity.Run)
		report := r.describe(attached.WorkerID, identity.Run)
		report.Sequence = sequence
		sequence = r.send(session, log.With("id", attached.WorkerID), attached, report, &claim)

		// Nothing more is taken until the next server has had a report.
		claim.Store(nil)
		r.taken.offer(nil)
		r.taken.hold(true)
	})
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

	log = log.With("run", identity.Run)
	if failure.Tries == 1 {
		log.InfoContext(ctx, "worker identity")
	} else {
		failure.Resolved = true
		r.Faults.WorkerIdentity(ctx, log, failure)
	}

	return identity
}

// describe returns what every report of a session says.
func (r Reporter) describe(workerID string, run int64) workloads.Report {
	var report workloads.Report

	report.ID, report.Run, report.Version = workerID, run, r.Version
	report.Capacity.CPUs, report.Capacity.Workloads = runtime.NumCPU(), 1
	report.OverheadMemoryBytes = overhead
	report.OS, report.Architecture = platformOf(r.Platform)
	report.Hypervisor, report.IsolationLevel = r.Hypervisor.Name(), r.Hypervisor.IsolationLevel()

	return report
}

// platformOf is what a report and a join call the system and the architecture of a
// platform that a release names such as darwin_arm64.
func platformOf(platform string) (string, string) {
	system, architecture, _ := strings.Cut(platform, "_")
	if system == "darwin" {
		system = macOS
	}

	return system, architecture
}

// send has one report open at a time, until ctx ends or the server has removed the
// worker. It returns the number of its last report.
func (r Reporter) send(
	ctx context.Context, log *slog.Logger, attached Attachment, report workloads.Report,
	claim *atomic.Pointer[workloads.Claim],
) int {
	var (
		last   answers
		unread string
	)

	for ctx.Err() == nil {
		began := time.Now()
		missed, err := r.attempt(ctx, log, &report, attached.Renewed)

		switch {
		case ctx.Err() != nil || errors.Is(err, workloads.ErrRemoved):
			return report.Sequence
		case errors.Is(err, errRenewed): // Open it again.
			continue
		}

		sayUnread(ctx, log, &unread, missed)

		if attached.Reached != nil && !errors.Is(err, errReportReplaced) {
			attached.Reached(err == nil)
		}

		next := last.next(ctx, log, began, cmp.Or(r.Interval, interval), err)
		claimAs(claim, report, err)

		if errors.Is(err, workloads.ErrRunSuperseded) {
			r.taken.offer(nil)
			r.taken.hold(true)
		}

		select {
		case <-ctx.Done():
		case <-time.After(time.Until(next)):
		}
	}

	return report.Sequence
}

// claimAs says who the worker is to the server after a report with the outcome
// err: the server takes messages about instances only of the run that it has saved.
func claimAs(claim *atomic.Pointer[workloads.Claim], report workloads.Report, err error) {
	switch {
	case errors.Is(err, errReportReplaced) || errors.Is(err, workloads.ErrRunSuperseded):
		claim.Store(nil)
	case err == nil:
		var sender workloads.Claim

		sender.WorkerID, sender.Run = report.ID, report.Run
		claim.Store(&sender)
	}
}

// answers is what the answers so far say about the log.
type answers struct {
	said *string // The error of the last line, or "" for an accepted report.
}

// next returns when the report after one that began at began may start: after an
// accepted one, pause after it did at the soonest, and after a failed one pause
// after it ended. The log gets a line only when the outcome changes.
func (a *answers) next(
	ctx context.Context, log *slog.Logger, began time.Time, pause time.Duration, err error,
) time.Time {
	next, outcome := began.Add(pause), ""
	if err != nil {
		next, outcome = time.Now().Add(pause), err.Error()
	}

	if a.said == nil || *a.said != outcome {
		a.said = &outcome

		note(ctx, log, err)
	}

	return next
}

// attempt measures the computer, reads the folders and sends the next report.
// Without a measurement, it sends none, so that the server never gets invented
// room. It returns why the list of instances isn't complete. The control number of
// the answer stays in report, stored before the folders are read for the next one.
func (r Reporter) attempt(
	ctx context.Context,
	log *slog.Logger,
	report *workloads.Report,
	renewed func() <-chan struct{},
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

	answer, err := r.sendOne(ctx, *report, renewed)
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

// sendOne sends a report. One that's open when a new certificate takes the place
// of the old one is cut off, and fails with errRenewed.
func (r Reporter) sendOne(
	ctx context.Context, report workloads.Report, renewed func() <-chan struct{},
) (workloads.Answer, error) {
	if renewed == nil {
		return r.Sender.Report(ctx, report)
	}

	replaced := renewed()

	own, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		select {
		case <-replaced:
			cancel()
		case <-own.Done():
		}
	}()

	answer, err := r.Sender.Report(own, report)
	if err != nil && ctx.Err() == nil {
		select {
		case <-replaced:
			return answer, errRenewed
		default:
		}
	}

	return answer, err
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
	case errors.Is(err, workloads.ErrRunSuperseded):
		log.WarnContext(ctx, "another program of this worker has a newer run, so this one "+
			"takes no work. Stop one of the two")
	default:
		log.WarnContext(ctx, "worker report failed", "error", err)
	}
}
