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

// Lifecycle checks what becomes of an instance after its claim: what a worker reports
// about it, how it ends, and how somebody stops it.
func Lifecycle(t *testing.T, store *Server, database *sql.DB, postgres bool) {
	t.Helper()

	fixture := &lifecycle{newContentFixture(t, store, database, postgres)}

	checkReportedInstances(t, fixture)
	checkOutcomes(t, fixture)
	checkEnds(t, fixture)
	checkStops(t, fixture)
	checkAnswers(t, fixture)
	checkLost(t, fixture)
	checkLateOutput(t, fixture)
	checkRemoval(t, fixture)
	checkWorkloadStates(t, fixture)
	checkDeletions(t, fixture)
}

// lifecycle is a database with workers and their claimed instances.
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

// next returns the worker's next report, with these instances.
func (member *testWorker) next(instances ...workloads.InstanceReport) workloads.Report {
	member.report.Sequence++
	member.report.Instances = instances

	return member.report
}

// send saves the worker's next report.
func (l *lifecycle) send(ctx context.Context, t *testing.T, member *testWorker,
	instances ...workloads.InstanceReport,
) {
	t.Helper()

	must(t, l.records.SaveWorkerReport(ctx, member.next(instances...)))
}

// claimed adds an instance that the worker has claimed.
func (l *lifecycle) claimed(ctx context.Context, t *testing.T, member *testWorker) string {
	t.Helper()

	instance := l.instance(ctx, t)
	must(
		t,
		ClaimInstance(
			ctx,
			l.database,
			l.key("workload_instance", instance),
			member.key,
			claimNumber,
		),
	)

	return instance
}

func (l *lifecycle) read(ctx context.Context, t *testing.T, instance string) workloads.Instance {
	t.Helper()

	got, err := l.records.ReadInstance(ctx, defaultProject, l.parents[instance], instance)
	must(t, err)

	return got
}

// running is the entry of an instance whose main process started then.
func running(instance string, phase workloads.Phase, started time.Time) workloads.InstanceReport {
	return workloads.InstanceReport{
		ID: instance, Reservation: claimNumber, Phase: phase, StartedAt: started, Progress: nil,
	}
}

// The first time that a worker gives for the instance of a main process stays. An old
// report, another worker, another reservation and an instance without a claim change
// nothing, and don't make the report invalid.
func checkReportedInstances(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	instance, waiting := fixture.claimed(ctx, t, mine), fixture.instance(ctx, t)
	untouched := fixture.claimed(ctx, t, mine)

	// The main process has ended before any report that it ran.
	fixture.send(ctx, t, mine, running(instance, workloads.PhaseEnding, atHour(first)))
	fixture.send(ctx, t, mine, running(instance, workloads.PhaseRunning, atHour(second)))

	got := fixture.read(ctx, t, instance)
	if !got.StartedAt.Equal(atHour(first)) || got.State != workloads.InstanceClaimed ||
		got.Outcome != "" {
		t.Errorf("got %s at %s, outcome %q", got.State, got.StartedAt, got.Outcome)
	}

	old := mine.next(running(untouched, workloads.PhaseRunning, atHour(third)))
	fixture.send(ctx, t, mine)

	for _, report := range []workloads.Report{old, older(old)} {
		must(t, fixture.records.SaveWorkerReport(ctx, report))
	}

	fixture.send(
		ctx,
		t,
		other,
		running(untouched, workloads.PhaseRunning, atHour(third)),
		running(
			typeid.New("workload_instance", time.Now(), idbytes.New()),
			workloads.PhasePreparing,
			atHour(third),
		),
	)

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
