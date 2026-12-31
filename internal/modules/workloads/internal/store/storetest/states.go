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

// A workload is running while the main process of its instance runs, and exited once
// that instance has ended.
func checkWorkloadStates(t *testing.T, fixture *lifecycle) {
	t.Helper()

	checkRunningWorkload(t, fixture)
	checkConfirmedEnds(t, fixture)
	checkOtherEnds(t, fixture)
	checkLateReports(t, fixture)
	checkFinalStates(t, fixture)
}

func (l *lifecycle) wantState(
	ctx context.Context, t *testing.T, instance string, want workloads.State,
) {
	t.Helper()

	if got := l.readWorkload(ctx, t, l.parents[instance]).State; got != want {
		t.Errorf("the workload is %s, want %s", got, want)
	}
}

// claimReserved claims a reserved instance, as its worker does.
func (l *lifecycle) claimReserved(
	ctx context.Context, t *testing.T, member *testWorker, instance string,
) workloads.Receipt {
	t.Helper()

	answer, err := l.records.Claim(ctx, member.claim(instance))
	must(t, err)

	return answer.Receipt
}

// provisioned adds an instance that the worker has claimed as a worker does, which
// moves its workload.
func (l *lifecycle) provisioned(
	ctx context.Context, t *testing.T, member *testWorker,
) (string, workloads.Receipt) {
	t.Helper()

	instance := l.reserved(ctx, t, member)
	receipt := l.claimReserved(ctx, t, member, instance)
	l.wantState(ctx, t, instance, workloads.WorkloadProvisioning)

	return instance, receipt
}

// ran reports that the main process of an instance runs.
func (l *lifecycle) ran(ctx context.Context, t *testing.T, member *testWorker, instance string) {
	t.Helper()

	l.send(ctx, t, member, running(instance, workloads.PhaseRunning, atHour(second)))
}

func checkRunningWorkload(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance, _ := fixture.provisioned(ctx, t, mine)

	fixture.send(ctx, t, mine, running(instance, workloads.PhaseStarting, time.Time{}))
	fixture.wantState(ctx, t, instance, workloads.WorkloadProvisioning)

	before := fixture.readWorkload(ctx, t, fixture.parents[instance]).Revision

	fixture.ran(ctx, t, mine, instance)
	fixture.ran(ctx, t, mine, instance)
	fixture.wantState(ctx, t, instance, workloads.WorkloadRunning)

	if got := fixture.readWorkload(ctx, t, fixture.parents[instance]).Revision; got != before+1 {
		t.Errorf("revision %d after %d", got, before)
	}

	// The outcome alone doesn't end the instance.
	must(t, fixture.record(ctx, mine.claim(instance), exited(0)))
	fixture.wantState(ctx, t, instance, workloads.WorkloadRunning)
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
			instance, _ := fixture.provisioned(ctx, t, mine)
			if reported {
				fixture.ran(ctx, t, mine, instance)
			}

			must(t, fixture.end(ctx, mine.claim(instance), end.result))

			if got := fixture.read(ctx, t, instance).Outcome; got != end.want {
				t.Errorf("got the outcome %s, want %s", got, end.want)
			}

			fixture.wantState(ctx, t, instance, workloads.WorkloadExited)
		}
	}
}

// The ends that no confirmation of a worker brings.
func checkOtherEnds(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	// A complete report leaves a claimed instance out.
	instance, receipt := fixture.provisioned(ctx, t, mine)
	fixture.ran(ctx, t, mine, instance)

	mine.report.Control, mine.report.Complete = &receipt.Control, true
	fixture.send(ctx, t, mine)
	fixture.wantState(ctx, t, instance, workloads.WorkloadExited)

	mine = fixture.worker(t)

	// A stop ends an instance without a claim, reserved or not.
	for _, instance := range []string{fixture.instance(ctx, t), fixture.reserved(ctx, t, mine)} {
		fixture.wantState(ctx, t, instance, workloads.WorkloadWaiting)

		_, err := fixture.stop(ctx, instance, time.Second)
		must(t, err)
		fixture.wantState(ctx, t, instance, workloads.WorkloadExited)
	}

	// Only a refusal for good ends an instance.
	for reason, want := range map[string]workloads.State{
		domain.DiskFull:      workloads.WorkloadWaiting,
		domain.ImageNotFound: workloads.WorkloadExited,
	} {
		instance := fixture.reserved(ctx, t, mine)
		must(t, fixture.records.Refuse(ctx, workloads.Refusal{
			Claim: mine.claim(instance), Reason: reason, Message: "",
		}))
		fixture.wantState(ctx, t, instance, want)
	}

	// The removal of a worker fails an instance that waits for it.
	mine = fixture.worker(t)
	instance = fixture.reserved(ctx, t, mine)
	fixture.force(ctx, t, mine)
	fixture.wantState(ctx, t, instance, workloads.WorkloadExited)
}

// A report that comes after the end changes nothing, also once a new claim has
// taken the workload back to provisioning.
func checkLateReports(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance, _ := fixture.provisioned(ctx, t, mine)
	must(t, fixture.end(ctx, mine.claim(instance), exited(0)))

	fixture.ran(ctx, t, mine, instance)
	fixture.wantState(ctx, t, instance, workloads.WorkloadExited)

	next := fixture.instance(ctx, t)
	_, err := fixture.database.ExecContext(ctx,
		"UPDATE workload_instances SET workload_id=$1 WHERE id=$2",
		fixture.key("workload", fixture.parents[instance]), fixture.key("workload_instance", next))
	must(t, err)

	fixture.parents[next] = fixture.parents[instance]
	fixture.reserve(ctx, t, next, mine, claimNumber)
	fixture.claimReserved(ctx, t, mine, next)

	fixture.ran(ctx, t, mine, instance)
	must(t, fixture.end(ctx, mine.claim(instance), exited(0)))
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
		instance, _ := fixture.provisioned(ctx, t, mine)
		// The database wants an end time for these two, and for no other.
		set := "UPDATE workloads SET state=$2 WHERE id=$1"
		if state == workloads.WorkloadTerminated || state == workloads.WorkloadLost {
			set = "UPDATE workloads SET state=$2, ended_at=created_at WHERE id=$1"
		}

		_, err := fixture.database.ExecContext(ctx, set,
			fixture.key("workload", fixture.parents[instance]), string(state))
		must(t, err)

		fixture.ran(ctx, t, mine, instance)
		fixture.wantState(ctx, t, instance, state)

		must(t, fixture.end(ctx, mine.claim(instance), exited(0)))
		fixture.wantState(ctx, t, instance, state)
	}
}
