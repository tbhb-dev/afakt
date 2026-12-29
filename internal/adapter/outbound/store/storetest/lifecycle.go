// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// Lifecycle checks what becomes of a start after its claim: what a worker reports
// about it, how it ends, and how somebody stops it.
func Lifecycle(t *testing.T, store records.Store, database *sql.DB, postgres bool) {
	t.Helper()

	fixture := &lifecycle{newContentFixture(t, store, database, postgres)}

	checkReportedStarts(t, fixture)
	checkOutcomes(t, fixture)
	checkEnds(t, fixture)
	checkStops(t, fixture)
	checkAnswers(t, fixture)
	checkLost(t, fixture)
	checkLateOutput(t, fixture)
	checkRemoval(t, fixture)
}

// lifecycle is a database with workers and their claimed starts.
type lifecycle struct{ *contentFixture }

// testWorker is a registered worker and the last report it sent.
type testWorker struct {
	id, key string
	report  worker.Report
}

// worker registers a new worker.
func (l *lifecycle) worker(t *testing.T) *testWorker {
	t.Helper()

	id := typeid.New("worker", time.Now(), idbytes.New())
	report := firstReport(id, "w-"+id[len("worker_"):])
	must(t, l.records.SaveWorkerReport(t.Context(), report))

	return &testWorker{id: report.ID, key: l.key("worker", report.ID), report: report}
}

// Register adds a worker with this ID, as its first report does.
func Register(ctx context.Context, store records.Store, id string) error {
	return errors.Join(store.SaveWorkerReport(ctx, firstReport(id, "studio")))
}

// firstReport is the report that registers a worker.
func firstReport(id, name string) worker.Report {
	var report worker.Report

	report.ID, report.Name = id, name
	report.OS, report.Architecture, report.Version = "linux", "amd64", "test"
	report.Run, report.Sequence = 1, 1

	return report
}

// next returns the worker's next report, with these starts.
func (member *testWorker) next(starts ...worker.StartReport) worker.Report {
	member.report.Sequence++
	member.report.Starts = starts

	return member.report
}

// send saves the worker's next report.
func (l *lifecycle) send(ctx context.Context, t *testing.T, member *testWorker,
	starts ...worker.StartReport,
) {
	t.Helper()

	must(t, l.records.SaveWorkerReport(ctx, member.next(starts...)))
}

// claimed adds a start that the worker has claimed.
func (l *lifecycle) claimed(ctx context.Context, t *testing.T, member *testWorker) string {
	t.Helper()

	start := l.start(ctx, t)
	must(t, ClaimStart(ctx, l.database, l.key("workload_start", start), member.key, claimNumber))

	return start
}

func (l *lifecycle) read(ctx context.Context, t *testing.T, start string) workload.Start {
	t.Helper()

	got, err := l.records.ReadWorkload.Start(ctx, defaultProject, l.parents[start], start)
	must(t, err)

	return got
}

// running is the entry of a start whose main process started then.
func running(start string, phase worker.Phase, started time.Time) worker.StartReport {
	return worker.StartReport{
		ID: start, Reservation: claimNumber, Phase: phase, StartedAt: started, Progress: nil,
	}
}

// The first time that a worker gives for the start of a main process stays. An old
// report, another worker, another reservation and a start without a claim change
// nothing, and don't make the report invalid.
func checkReportedStarts(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	start, waiting := fixture.claimed(ctx, t, mine), fixture.start(ctx, t)
	untouched := fixture.claimed(ctx, t, mine)

	// The main process has ended before any report that it ran.
	fixture.send(ctx, t, mine, running(start, worker.Ending, atHour(first)))
	fixture.send(ctx, t, mine, running(start, worker.Running, atHour(second)))

	got := fixture.read(ctx, t, start)
	if !got.StartedAt.Equal(atHour(first)) || got.State != workload.StartClaimed ||
		got.Outcome != "" {
		t.Errorf("got %s at %s, outcome %q", got.State, got.StartedAt, got.Outcome)
	}

	old := mine.next(running(untouched, worker.Running, atHour(third)))
	fixture.send(ctx, t, mine)

	for _, report := range []worker.Report{old, older(old)} {
		must(t, fixture.records.SaveWorkerReport(ctx, report))
	}

	fixture.send(ctx, t, other, running(untouched, worker.Running, atHour(third)),
		running(typeid.New("workload_start", time.Now(), idbytes.New()), worker.Preparing,
			atHour(third)))

	moved := running(untouched, worker.Running, atHour(third))
	moved.Reservation++
	fixture.send(ctx, t, mine, moved, running(waiting, worker.Preparing, atHour(third)),
		running(untouched, worker.Preparing, time.Time{}))

	for _, id := range []string{untouched, waiting} {
		if got := fixture.read(ctx, t, id); !got.StartedAt.IsZero() {
			t.Errorf("%s got the time %s", got.State, got.StartedAt)
		}
	}
}

// older is the report of an earlier run of the worker.
func older(report worker.Report) worker.Report {
	report.Run--
	report.Sequence += 100

	return report
}
