// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// A workload is running while the main process of its start runs, and exited once
// that start has ended.
func checkWorkloadStates(t *testing.T, fixture *lifecycle) {
	t.Helper()

	checkRunningWorkload(t, fixture)
	checkConfirmedEnds(t, fixture)
	checkOtherEnds(t, fixture)
	checkLateReports(t, fixture)
	checkFinalStates(t, fixture)
}

func (l *lifecycle) wantState(
	ctx context.Context, t *testing.T, start string, want workloads.State,
) {
	t.Helper()

	if got := l.readWorkload(ctx, t, l.parents[start]).State; got != want {
		t.Errorf("the workload is %s, want %s", got, want)
	}
}

// claimReserved claims a reserved start, as its worker does.
func (l *lifecycle) claimReserved(
	ctx context.Context, t *testing.T, member *testWorker, start string,
) workloads.Receipt {
	t.Helper()

	answer, err := l.records.Claim(ctx, member.claim(start))
	must(t, err)

	return answer.Receipt
}

// provisioned adds a start that the worker has claimed as a worker does, which
// moves its workload.
func (l *lifecycle) provisioned(
	ctx context.Context, t *testing.T, member *testWorker,
) (string, workloads.Receipt) {
	t.Helper()

	start := l.reserved(ctx, t, member)
	receipt := l.claimReserved(ctx, t, member, start)
	l.wantState(ctx, t, start, workloads.WorkloadProvisioning)

	return start, receipt
}

// ran reports that the main process of a start runs.
func (l *lifecycle) ran(ctx context.Context, t *testing.T, member *testWorker, start string) {
	t.Helper()

	l.send(ctx, t, member, running(start, workloads.PhaseRunning, atHour(second)))
}

func checkRunningWorkload(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start, _ := fixture.provisioned(ctx, t, mine)

	fixture.send(ctx, t, mine, running(start, workloads.PhaseStarting, time.Time{}))
	fixture.wantState(ctx, t, start, workloads.WorkloadProvisioning)

	before := fixture.readWorkload(ctx, t, fixture.parents[start]).Revision

	fixture.ran(ctx, t, mine, start)
	fixture.ran(ctx, t, mine, start)
	fixture.wantState(ctx, t, start, workloads.WorkloadRunning)

	if got := fixture.readWorkload(ctx, t, fixture.parents[start]).Revision; got != before+1 {
		t.Errorf("revision %d after %d", got, before)
	}

	// The outcome alone doesn't end the start.
	must(t, fixture.record(ctx, mine.claim(start), exited(0)))
	fixture.wantState(ctx, t, start, workloads.WorkloadRunning)
}

// A confirmed end has any outcome, with or without a report that the process ran.
func checkConfirmedEnds(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	stopped, lost := exited(0), exited(0)
	stopped.ExitCode, stopped.Reason = nil, workloads.StoppedReason
	lost.ExitCode, lost.Reason = nil, workloads.LostReason

	for _, end := range []struct {
		result workloads.Result
		want   workloads.Outcome
	}{
		{exited(0), workloads.OutcomeSucceeded},
		{exited(1), workloads.OutcomeFailed},
		{stopped, workloads.OutcomeStopped},
		{lost, workloads.OutcomeLost},
	} {
		for _, reported := range []bool{true, false} {
			start, _ := fixture.provisioned(ctx, t, mine)
			if reported {
				fixture.ran(ctx, t, mine, start)
			}

			must(t, fixture.end(ctx, mine.claim(start), end.result))

			if got := fixture.read(ctx, t, start).Outcome; got != end.want {
				t.Errorf("got the outcome %s, want %s", got, end.want)
			}

			fixture.wantState(ctx, t, start, workloads.WorkloadExited)
		}
	}
}

// The ends that no confirmation of a worker brings.
func checkOtherEnds(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	// A complete report leaves a claimed start out.
	start, receipt := fixture.provisioned(ctx, t, mine)
	fixture.ran(ctx, t, mine, start)

	mine.report.Control, mine.report.Complete = &receipt.Control, true
	fixture.send(ctx, t, mine)
	fixture.wantState(ctx, t, start, workloads.WorkloadExited)

	mine = fixture.worker(t)

	// A stop ends a start without a claim, reserved or not.
	for _, start := range []string{fixture.start(ctx, t), fixture.reserved(ctx, t, mine)} {
		fixture.wantState(ctx, t, start, workloads.WorkloadWaiting)

		_, err := fixture.stop(ctx, start, time.Second)
		must(t, err)
		fixture.wantState(ctx, t, start, workloads.WorkloadExited)
	}

	// Only a refusal for good ends a start.
	for reason, want := range map[string]workloads.State{
		domain.DiskFull:      workloads.WorkloadWaiting,
		domain.ImageNotFound: workloads.WorkloadExited,
	} {
		start := fixture.reserved(ctx, t, mine)
		must(t, fixture.records.Refuse(ctx, workloads.Refusal{
			Claim: mine.claim(start), Reason: reason, Message: "",
		}))
		fixture.wantState(ctx, t, start, want)
	}

	// The removal of a worker fails a start that waits for it.
	mine = fixture.worker(t)
	start = fixture.reserved(ctx, t, mine)
	fixture.force(ctx, t, mine)
	fixture.wantState(ctx, t, start, workloads.WorkloadExited)
}

// A report that comes after the end changes nothing, also once a new claim has
// taken the workload back to provisioning.
func checkLateReports(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start, _ := fixture.provisioned(ctx, t, mine)
	must(t, fixture.end(ctx, mine.claim(start), exited(0)))

	fixture.ran(ctx, t, mine, start)
	fixture.wantState(ctx, t, start, workloads.WorkloadExited)

	next := fixture.start(ctx, t)
	_, err := fixture.database.ExecContext(ctx,
		"UPDATE workload_starts SET workload_id=$1 WHERE id=$2",
		fixture.key("workload", fixture.parents[start]), fixture.key("workload_start", next))
	must(t, err)

	fixture.parents[next] = fixture.parents[start]
	fixture.reserve(ctx, t, next, mine, claimNumber)
	fixture.claimReserved(ctx, t, mine, next)

	fixture.ran(ctx, t, mine, start)
	must(t, fixture.end(ctx, mine.claim(start), exited(0)))
	fixture.wantState(ctx, t, next, workloads.WorkloadProvisioning)
}

// Neither a report nor an end changes a workload in a final state.
func checkFinalStates(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	for _, state := range []workloads.State{
		workloads.WorkloadTerminating, workloads.WorkloadTerminated,
		workloads.WorkloadQuarantined, workloads.WorkloadLost,
	} {
		start, _ := fixture.provisioned(ctx, t, mine)
		// The database wants an end time for these two, and for no other.
		set := "UPDATE workloads SET state=$2 WHERE id=$1"
		if state == workloads.WorkloadTerminated || state == workloads.WorkloadLost {
			set = "UPDATE workloads SET state=$2, ended_at=created_at WHERE id=$1"
		}

		_, err := fixture.database.ExecContext(ctx, set,
			fixture.key("workload", fixture.parents[start]), string(state))
		must(t, err)

		fixture.ran(ctx, t, mine, start)
		fixture.wantState(ctx, t, start, state)

		must(t, fixture.end(ctx, mine.claim(start), exited(0)))
		fixture.wantState(ctx, t, start, state)
	}
}
