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

// A workload is active while its instance is open, and finished once that instance
// has ended. Each instance's phase follows what its worker says of it.
func checkWorkloadStates(t *testing.T, fixture *lifecycle) {
	t.Helper()

	checkRunningWorkload(t, fixture)
	checkConfirmedEnds(t, fixture)
	checkOtherEnds(t, fixture)
	checkNoFurtherInstance(t, fixture)
	checkFinalStates(t, fixture)
}

func (l *lifecycle) wantPhase(
	ctx context.Context, t *testing.T, instance string, want workloads.WorkloadPhase,
) {
	t.Helper()

	if got := l.readWorkload(ctx, t, l.parents[instance]).Phase; got != want {
		t.Errorf("the workload is %s, want %s", got, want)
	}
}

func (l *lifecycle) wantBoot(
	ctx context.Context, t *testing.T, instance string, want workloads.InstancePhase,
) {
	t.Helper()

	if got, _ := l.read(ctx, t, instance).Status(); got != want {
		t.Errorf("the instance is %s, want %s", got, want)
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

// provisioned adds an instance that the worker has claimed as a worker does.
func (l *lifecycle) provisioned(
	ctx context.Context, t *testing.T, member *testWorker,
) (string, workloads.Receipt) {
	t.Helper()

	instance := l.reserved(ctx, t, member)
	receipt := l.claimReserved(ctx, t, member, instance)
	l.wantPhase(ctx, t, instance, workloads.WorkloadActive)
	l.wantBoot(ctx, t, instance, workloads.InstancePhaseProvisioning)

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
	fixture.wantBoot(ctx, t, instance, workloads.InstancePhaseProvisioning)

	before := fixture.readWorkload(ctx, t, fixture.parents[instance]).Revision

	fixture.ran(ctx, t, mine, instance)
	fixture.wantBoot(ctx, t, instance, workloads.InstancePhaseRunning)
	fixture.wantPhase(ctx, t, instance, workloads.WorkloadActive)

	if got := fixture.readWorkload(ctx, t, fixture.parents[instance]).Revision; got != before {
		t.Errorf("a running instance changed the workload: revision %d after %d", got, before)
	}

	// The outcome alone doesn't end the instance.
	must(t, fixture.record(ctx, mine.claim(instance), exited(0)))
	fixture.wantBoot(ctx, t, instance, workloads.InstancePhaseStopping)
	fixture.wantPhase(ctx, t, instance, workloads.WorkloadActive)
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
		boot   workloads.InstancePhase
	}{
		{exited(0), workloads.OutcomeSucceeded, workloads.InstancePhaseSucceeded},
		{exited(1), workloads.OutcomeFailed, workloads.InstancePhaseFailed},
		{stopped, workloads.OutcomeStopped, workloads.InstancePhaseFailed},
		{lost, workloads.OutcomeLost, workloads.InstancePhaseLost},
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

			// A failed instance finishes its workload as a succeeded one does.
			fixture.wantBoot(ctx, t, instance, end.boot)
			fixture.wantPhase(ctx, t, instance, workloads.WorkloadFinished)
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
	fixture.wantPhase(ctx, t, instance, workloads.WorkloadFinished)
	fixture.wantBoot(ctx, t, instance, workloads.InstancePhaseLost)

	mine = fixture.worker(t)

	// A stop ends an instance without a claim, reserved or not.
	for _, instance := range []string{fixture.instance(ctx, t), fixture.reserved(ctx, t, mine)} {
		fixture.wantPhase(ctx, t, instance, workloads.WorkloadActive)
		fixture.wantBoot(ctx, t, instance, workloads.InstancePhaseWaiting)

		_, err := fixture.stop(ctx, instance, time.Second)
		must(t, err)
		fixture.wantPhase(ctx, t, instance, workloads.WorkloadFinished)
		fixture.wantBoot(ctx, t, instance, workloads.InstancePhaseFailed)
	}

	// Only a refusal for good ends an instance.
	for reason, want := range map[string]workloads.WorkloadPhase{
		domain.DiskFull:      workloads.WorkloadActive,
		domain.ImageNotFound: workloads.WorkloadFinished,
	} {
		instance := fixture.reserved(ctx, t, mine)
		must(t, fixture.records.Refuse(ctx, workloads.Refusal{
			Claim: mine.claim(instance), Reason: reason, Message: "",
		}))
		fixture.wantPhase(ctx, t, instance, want)
	}

	// The removal of a worker fails an instance that waits for it.
	mine = fixture.worker(t)
	instance = fixture.reserved(ctx, t, mine)
	fixture.force(ctx, t, mine)
	fixture.wantPhase(ctx, t, instance, workloads.WorkloadFinished)
}

// A finished workload gets no further boot. A report about the ended instance
// changes nothing, and no claim takes another one, even if its row were there.
func checkNoFurtherInstance(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance, _ := fixture.provisioned(ctx, t, mine)
	must(t, fixture.end(ctx, mine.claim(instance), exited(0)))

	fixture.ran(ctx, t, mine, instance)
	fixture.wantPhase(ctx, t, instance, workloads.WorkloadFinished)

	next := fixture.instance(ctx, t)
	_, err := fixture.database.ExecContext(ctx,
		"UPDATE workload_instances SET workload_id=$1 WHERE id=$2",
		fixture.key("workload", fixture.parents[instance]), fixture.key("workload_instance", next))
	must(t, err)

	fixture.parents[next] = fixture.parents[instance]
	fixture.reserve(ctx, t, next, mine, claimNumber)

	_, err = fixture.records.Claim(ctx, mine.claim(next))
	wantError(t, err, workloads.ErrClaimRefused)
	fixture.wantPhase(ctx, t, next, workloads.WorkloadFinished)
}

// Neither a report nor an end changes a workload that's past active.
func checkFinalStates(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	for _, phase := range []workloads.WorkloadPhase{
		workloads.WorkloadTerminating, workloads.WorkloadTerminated, workloads.WorkloadLost,
	} {
		instance, _ := fixture.provisioned(ctx, t, mine)
		// The database wants an end time for these two, and for no other.
		set := "UPDATE workloads SET phase=$2 WHERE id=$1"
		if phase == workloads.WorkloadTerminated || phase == workloads.WorkloadLost {
			set = "UPDATE workloads SET phase=$2, ended_at=created_at WHERE id=$1"
		}

		_, err := fixture.database.ExecContext(ctx, set,
			fixture.key("workload", fixture.parents[instance]), string(phase))
		must(t, err)

		fixture.ran(ctx, t, mine, instance)
		fixture.wantPhase(ctx, t, instance, phase)

		must(t, fixture.end(ctx, mine.claim(instance), exited(0)))
		fixture.wantPhase(ctx, t, instance, phase)
	}
}
