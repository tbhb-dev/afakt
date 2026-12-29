// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// checkRemoval checks what a removal does with the workloads of a worker.
func checkRemoval(t *testing.T, fixture *lifecycle) {
	t.Helper()

	checkRefusedInEachState(t, fixture)
	checkListBound(t, fixture)
	checkRemovalBesideDisks(t, fixture)
}

// held adds a workload whose disks are on the worker.
func (l *lifecycle) held(
	ctx context.Context, t *testing.T, member *testWorker, state workload.State,
) string {
	t.Helper()

	id := typeid.New("workload", time.Now(), idbytes.New())
	must(t, InsertWorkload(ctx, l.database, l.key("workload", id),
		l.key("project", defaultProject), "", "{}"))
	l.disks(ctx, t, id, member, state)

	return id
}

// disks puts a workload's disks on the worker.
func (l *lifecycle) disks(
	ctx context.Context, t *testing.T, id string, member *testWorker, state workload.State,
) {
	t.Helper()

	set := "UPDATE workloads SET worker_id=$2, state=$3 WHERE id=$1"
	if state == workload.Terminated || state == workload.Lost {
		set = "UPDATE workloads SET worker_id=$2, state=$3, ended_at=created_at WHERE id=$1"
	}

	_, err := l.database.ExecContext(ctx, set, l.key("workload", id), member.key, string(state))
	must(t, err)
}

// remove removes a worker that nobody has changed.
func (l *lifecycle) remove(ctx context.Context, member *testWorker) error {
	return errors.Join(l.records.RemoveWorker(ctx, member.id, 1))
}

// refused removes a worker and expects the refusal with its workloads.
func (l *lifecycle) refused(ctx context.Context, t *testing.T, member *testWorker) worker.Held {
	t.Helper()

	err := l.remove(ctx, member)

	held, is := errors.AsType[*worker.HasWorkloadsError](err)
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

	for _, state := range []workload.State{
		workload.Waiting, workload.Provisioning, workload.Created, workload.Running,
		workload.Exited, workload.Terminating, workload.Quarantined,
	} {
		mine := fixture.worker(t)
		id := fixture.held(ctx, t, mine, state)
		want := worker.HeldWorkload{ID: id, Name: "", State: string(state)}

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

	for _, state := range []workload.State{workload.Terminated, workload.Lost} {
		mine := fixture.worker(t)
		fixture.held(ctx, t, mine, state)
		must(t, fixture.remove(ctx, mine))
	}

	// A claimed start keeps its worker, also before the workload names it.
	mine := fixture.worker(t)
	fixture.claimed(ctx, t, mine)

	if held := fixture.refused(ctx, t, mine); held.Total != 1 {
		t.Errorf("a claimed start: got %+v", held)
	}
}

func checkListBound(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	const total = worker.MaxListedWorkloads + 3

	for range total {
		fixture.held(ctx, t, mine, workload.Exited)
	}

	held := fixture.refused(ctx, t, mine)
	if held.Total != total || len(held.Workloads) != worker.MaxListedWorkloads {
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
	id := fixture.held(ctx, t, mine, workload.Terminated)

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
		fixture.key("workload", id))
	must(t, err)
	must(t, transaction.Commit())

	if _, is := errors.AsType[*worker.HasWorkloadsError](<-done); !is {
		t.Error("the removal missed the disks of a workload")
	}
}
