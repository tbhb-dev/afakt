// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// checkRemoval checks what a removal does with the workloads of a worker.
func checkRemoval(t *testing.T, fixture *lifecycle) {
	t.Helper()

	checkRefusedInEachState(t, fixture)
	checkWholeList(t, fixture)
	checkRemovalBesideDisks(t, fixture)
	checkForcedInEachState(t, fixture)
	checkWaitingInstances(t, fixture)
	checkForceKeepsOutcome(t, fixture)
}

// held adds a workload whose disks are on the worker.
func (l *lifecycle) held(
	ctx context.Context, t *testing.T, member *testWorker, state workloads.State,
) string {
	t.Helper()

	parent := typeid.New("workload", time.Now(), idbytes.New())
	must(t, InsertWorkload(ctx, l.database, l.key("workload", parent),
		l.key("project", defaultProject), "", "{}"))
	l.disks(ctx, t, parent, member, state)

	return parent
}

// disks puts a workload's disks on the worker.
func (l *lifecycle) disks(
	ctx context.Context, t *testing.T, parent string, member *testWorker, state workloads.State,
) {
	t.Helper()

	set := "UPDATE workloads SET worker_id=$2, state=$3 WHERE id=$1"
	if state == workloads.WorkloadTerminated || state == workloads.WorkloadLost {
		set = "UPDATE workloads SET worker_id=$2, state=$3, ended_at=created_at WHERE id=$1"
	}

	_, err := l.database.ExecContext(ctx, set, l.key("workload", parent), member.key, string(state))
	must(t, err)
}

// remove removes a worker that nobody has changed.
func (l *lifecycle) remove(ctx context.Context, member *testWorker) error {
	_, err := l.records.RemoveWorker(ctx, member.id, 1, false)

	return errors.Join(err)
}

// refused removes a worker and expects the refusal with its workloads.
func (l *lifecycle) refused(ctx context.Context, t *testing.T, member *testWorker) workloads.Held {
	t.Helper()

	err := l.remove(ctx, member)

	held, is := errors.AsType[*workloads.HasWorkloadsError](err)
	if !is {
		t.Fatalf("got %v, want the workloads of the worker", err)
	}

	_, err = l.records.ReadWorker(ctx, member.id)
	must(t, err)

	return held.Held
}

// Every state but terminated and lost keeps a worker, also exited, whose disks
// are there.
func checkRefusedInEachState(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()

	for _, state := range []workloads.State{
		workloads.WorkloadWaiting, workloads.WorkloadProvisioning, workloads.WorkloadCreated, workloads.WorkloadRunning,
		workloads.WorkloadExited, workloads.WorkloadTerminating, workloads.WorkloadQuarantined,
	} {
		mine := fixture.worker(t)
		parent := fixture.held(ctx, t, mine, state)
		want := workloads.HeldWorkload{ID: parent, Name: "", State: string(state)}

		held := fixture.refused(ctx, t, mine)
		if held.Total != 1 || len(held.Workloads) != 1 || held.Workloads[0] != want {
			t.Errorf("%s: got %+v", state, held)
		}

		read, err := fixture.records.HeldWorkloads(ctx, mine.id)
		must(t, err)

		if read.Total != 1 {
			t.Errorf("%s: the view has %+v", state, read)
		}
	}

	for _, state := range []workloads.State{workloads.WorkloadTerminated, workloads.WorkloadLost} {
		mine := fixture.worker(t)
		fixture.held(ctx, t, mine, state)
		must(t, fixture.remove(ctx, mine))
	}

	// A claimed instance keeps its worker, also before the workload names it.
	mine := fixture.worker(t)
	fixture.claimed(ctx, t, mine)

	if held := fixture.refused(ctx, t, mine); held.Total != 1 {
		t.Errorf("a claimed instance: got %+v", held)
	}
}

// A list that left some out would hide what a forced removal loses.
func checkWholeList(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	const total = 53

	for range total {
		fixture.held(ctx, t, mine, workloads.WorkloadExited)
	}

	held := fixture.refused(ctx, t, mine)
	if held.Total != total || len(held.Workloads) != total {
		t.Errorf("got %d of %d", len(held.Workloads), held.Total)
	}
}

// reach is long enough for the second transaction to reach the row that the
// first one holds.
const reach = 200 * time.Millisecond

// A workload that gets its disks while the removal waits for the worker keeps
// it, and nothing gets disks on a removed one.
func checkRemovalBesideDisks(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	parent := fixture.held(ctx, t, mine, workloads.WorkloadTerminated)

	transaction, err := fixture.database.BeginTx(ctx, nil)
	must(t, err)

	defer func() { _ = transaction.Rollback() }()

	_, err = transaction.ExecContext(ctx,
		"UPDATE workers SET control_no=control_no+1 WHERE id=$1", mine.key)
	must(t, err)

	done := make(chan error, 1)

	go func() { done <- fixture.remove(ctx, mine) }()

	<-time.After(reach)

	_, err = transaction.ExecContext(ctx,
		"UPDATE workloads SET state='exited', ended_at=NULL WHERE id=$1",
		fixture.key("workload", parent))
	must(t, err)
	must(t, transaction.Commit())

	if _, is := errors.AsType[*workloads.HasWorkloadsError](<-done); !is {
		t.Error("the removal missed the disks of a workload")
	}
}

// force removes a worker with its workloads.
func (l *lifecycle) force(ctx context.Context, t *testing.T, member *testWorker) workloads.Held {
	t.Helper()

	lost, err := l.records.RemoveWorker(ctx, member.id, 1, true)
	must(t, err)

	return lost
}

// readWorkload reads a workload of the fixture.
func (l *lifecycle) readWorkload(
	ctx context.Context,
	t *testing.T,
	id string,
) workloads.WorkloadRecord {
	t.Helper()

	got, err := l.records.Record(ctx, defaultProject, id)
	must(t, err)

	return got
}

// With force, each workload of the worker is lost, also a terminating one, and
// its name is free again. One that has ended stays as it was.
func checkForcedInEachState(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	const states = 7

	live := make([]string, 0, states)
	live = append(live, fixture.held(ctx, t, mine, workloads.WorkloadWaiting))

	for _, state := range []workloads.State{
		workloads.WorkloadProvisioning, workloads.WorkloadCreated, workloads.WorkloadRunning,
		workloads.WorkloadExited, workloads.WorkloadTerminating, workloads.WorkloadQuarantined,
	} {
		live = append(live, fixture.held(ctx, t, mine, state))
	}

	done := fixture.held(ctx, t, mine, workloads.WorkloadTerminated)
	_, err := fixture.database.ExecContext(ctx, "UPDATE workloads SET name=$2 WHERE id=$1",
		fixture.key("workload", live[0]), "again")
	must(t, err)

	if lost := fixture.force(ctx, t, mine); lost.Total != len(live) {
		t.Errorf("got %+v", lost)
	}

	for _, id := range live {
		got := fixture.readWorkload(ctx, t, id)
		if got.State != workloads.WorkloadLost || got.Reason != domain.Unconfirmed ||
			got.EndedAt.IsZero() {
			t.Errorf("got %+v", got)
		}
	}

	if got := fixture.readWorkload(ctx, t, done); got.State != workloads.WorkloadTerminated {
		t.Errorf("an ended workload became %s", got.State)
	}

	must(t, InsertWorkload(ctx, fixture.database,
		fixture.key("workload", typeid.New("workload", time.Now(), idbytes.New())),
		fixture.key("project", defaultProject), "again", "{}"))
}

// Any removal ends the instances that name the worker without a claim. Nothing of
// them ran, so their output is empty.
func checkWaitingInstances(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()

	for _, force := range []bool{false, true} {
		for _, state := range []workloads.InstanceState{workloads.InstanceReserved, workloads.InstanceWithdrawn} {
			mine := fixture.worker(t)
			instance := fixture.instance(ctx, t)
			fixture.move(ctx, t, instance, state, mine)

			_, err := fixture.records.RemoveWorker(ctx, mine.id, 1, force)
			must(t, err)

			got := fixture.read(ctx, t, instance)
			if got.State != workloads.InstanceEnded || got.Outcome != workloads.OutcomeFailed ||
				got.Reason != domain.NoWorkerFits || got.OutputMissing ||
				got.Stdout.State() != workloads.StreamEmpty {
				t.Errorf("a %s instance after a removal (force %t): %+v", state, force, got)
			}
		}
	}

	// A workload that goes with the worker takes its waiting instance along.
	mine := fixture.worker(t)
	instance := fixture.instance(ctx, t)
	fixture.disks(ctx, t, fixture.parents[instance], mine, workloads.WorkloadExited)
	fixture.force(ctx, t, mine)

	if got := fixture.read(ctx, t, instance); got.State != workloads.InstanceEnded ||
		got.Reason != domain.NoWorkerFits {
		t.Errorf("a waiting instance of a lost workload: %+v", got)
	}
}

// A claimed instance of a removed worker is lost and frees its room. An outcome
// that it has stays. A late end of the removed worker changes nothing.
func checkForceKeepsOutcome(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	open, known := fixture.claimed(ctx, t, mine), fixture.claimed(ctx, t, mine)
	must(t, fixture.record(ctx, mine.claim(known), exited(0)))
	fixture.force(ctx, t, mine)

	got := fixture.read(ctx, t, open)
	if got.State != workloads.InstanceEnded || got.Outcome != workloads.OutcomeLost ||
		got.Reason != domain.Unconfirmed || !got.OutputMissing {
		t.Errorf("a claimed instance: %+v", got)
	}

	if kept := fixture.read(
		ctx,
		t,
		known,
	); kept.Outcome != workloads.OutcomeSucceeded ||
		kept.Reason != "" ||
		kept.State != workloads.InstanceEnded {
		t.Errorf("an instance with an outcome: %+v", kept)
	}

	must(t, fixture.end(ctx, mine.claim(open), exited(0)))
	must(t, fixture.record(ctx, mine.claim(open), exited(0)))

	if after := fixture.read(ctx, t, open); !reflect.DeepEqual(after, got) {
		t.Errorf("a late end changed the instance: %+v", after)
	}

	if taken := fixture.room(ctx, t, mine); taken != 0 {
		t.Errorf("a removed worker's instances take %d rooms", taken)
	}
}
