// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Lifecycle checks what becomes of a start after its claim: what a worker reports
// about it, how it ends, and how somebody stops it.
func Lifecycle(t *testing.T, store *Server, database *sql.DB, postgres bool) {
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
	checkWorkloadStates(t, fixture)
}

// lifecycle is a database with workers and their claimed starts.
type lifecycle struct{ *contentFixture }

// testWorker is a registered worker and the last report it sent.
type testWorker struct {
	id, key string
	report  workloads.Report
}

// worker registers a new worker.
func (l *lifecycle) worker(t *testing.T) *testWorker {
	t.Helper()

	id := typeid.New("worker", time.Now(), idbytes.New())
	report := firstReport(id, "w-"+id[len("worker_"):])
	must(t, l.records.SaveWorkerReport(t.Context(), report))

	return &testWorker{id: report.ID, key: l.key("worker", report.ID), report: report}
}

// firstReport is the report that registers a worker.
func firstReport(id, name string) workloads.Report {
	var report workloads.Report

	report.ID, report.Name = id, name
	report.OS, report.Architecture, report.Version = "linux", "amd64", "test"
	report.Run, report.Sequence = 1, 1

	return report
}

// next returns the worker's next report, with these starts.
func (member *testWorker) next(starts ...workloads.StartReport) workloads.Report {
	member.report.Sequence++
	member.report.Starts = starts

	return member.report
}

// send saves the worker's next report.
func (l *lifecycle) send(ctx context.Context, t *testing.T, member *testWorker,
	starts ...workloads.StartReport,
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

func (l *lifecycle) read(ctx context.Context, t *testing.T, start string) workloads.Start {
	t.Helper()

	got, err := l.records.ReadStart(ctx, defaultProject, l.parents[start], start)
	must(t, err)

	return got
}

// running is the entry of a start whose main process started then.
func running(start string, phase workloads.Phase, started time.Time) workloads.StartReport {
	return workloads.StartReport{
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
	fixture.send(ctx, t, mine, running(start, workloads.PhaseEnding, atHour(first)))
	fixture.send(ctx, t, mine, running(start, workloads.PhaseRunning, atHour(second)))

	got := fixture.read(ctx, t, start)
	if !got.StartedAt.Equal(atHour(first)) || got.State != workloads.StartClaimed ||
		got.Outcome != "" {
		t.Errorf("got %s at %s, outcome %q", got.State, got.StartedAt, got.Outcome)
	}

	old := mine.next(running(untouched, workloads.PhaseRunning, atHour(third)))
	fixture.send(ctx, t, mine)

	for _, report := range []workloads.Report{old, older(old)} {
		must(t, fixture.records.SaveWorkerReport(ctx, report))
	}

	fixture.send(ctx, t, other, running(untouched, workloads.PhaseRunning, atHour(third)),
		running(typeid.New("workload_start", time.Now(), idbytes.New()), workloads.PhasePreparing,
			atHour(third)))

	moved := running(untouched, workloads.PhaseRunning, atHour(third))
	moved.Reservation++
	fixture.send(ctx, t, mine, moved, running(waiting, workloads.PhasePreparing, atHour(third)),
		running(untouched, workloads.PhasePreparing, time.Time{}))

	for _, id := range []string{untouched, waiting} {
		if got := fixture.read(ctx, t, id); !got.StartedAt.IsZero() {
			t.Errorf("%s got the time %s", got.State, got.StartedAt)
		}
	}
}

// older is the report of an earlier run of the worker.
func older(report workloads.Report) workloads.Report {
	report.Run--
	report.Sequence += 100

	return report
}
