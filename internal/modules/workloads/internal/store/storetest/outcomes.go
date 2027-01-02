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
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// claim is the worker's claim of an instance, with its current run.
func (member *testWorker) claim(instance string) workloads.Claim {
	return workloads.Claim{
		InstanceID: instance, WorkerID: member.id, Run: member.report.Run,
		Reservation: claimNumber,
	}
}

// room counts the instances that take room on a worker.
func (l *lifecycle) room(ctx context.Context, t *testing.T, member *testWorker) int {
	t.Helper()

	var taken int

	must(t, l.database.QueryRowContext(ctx, `SELECT count(*) FROM workload_instances
		WHERE worker_id=$1 AND state IN ('reserved', 'claimed')`, member.key).Scan(&taken))

	return taken
}

// exited is the result of a main process that ran and exited.
func exited(code int) workloads.Result {
	return workloads.Result{
		ExitCode: new(code), Reason: "", StartedAt: atHour(second), FinishedAt: atHour(third),
		Stdout: workloads.ResultStream{Size: 0, Missing: false},
		Stderr: workloads.ResultStream{Size: 0, Missing: false},
	}
}

// notHeldWith says how a claim of notHeld is refused. Another worker's instance, and
// one without a worker, is one that doesn't exist.
func notHeldWith(name string) error {
	if name == foreignWorker || name == unclaimedInstance {
		return workloads.ErrWorkloadNotFound
	}

	return workloads.ErrClaimRefused
}

const (
	foreignWorker     = "a foreign worker"
	unclaimedInstance = "an instance before a claim"
)

// notHeld returns claims that don't hold a claimed instance of the worker: each has
// one value that's wrong.
func notHeld(mine, other *testWorker, instance, waiting string) map[string]workloads.Claim {
	change := func(alter func(*workloads.Claim)) workloads.Claim {
		claim := mine.claim(instance)
		alter(&claim)

		return claim
	}

	return map[string]workloads.Claim{
		foreignWorker: change(func(c *workloads.Claim) {
			c.WorkerID, c.Run = other.id, other.report.Run
		}),
		"an unknown worker": change(func(c *workloads.Claim) {
			c.WorkerID = typeid.New("worker", time.Now(), idbytes.New())
		}),
		"an old run":          change(func(c *workloads.Claim) { c.Run-- }),
		"a later run":         change(func(c *workloads.Claim) { c.Run++ }),
		"a wrong reservation": change(func(c *workloads.Claim) { c.Reservation++ }),
		unclaimedInstance:     change(func(c *workloads.Claim) { c.InstanceID = waiting }),
	}
}

// Only the worker with the matching claim says how an instance's main process ended.
// The first outcome stays, shows at once, and the instance keeps its room.
func checkOutcomes(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	instance, waiting := fixture.claimed(ctx, t, mine), fixture.instance(ctx, t)

	record := func(claim workloads.Claim, result workloads.Result) error {
		return fixture.records.RecordOutcome(ctx,
			workloads.OutcomeReport{Claim: claim, Result: result})
	}

	for name, claim := range notHeld(mine, other, instance, waiting) {
		err := record(claim, exited(0))
		if !errors.Is(err, notHeldWith(name)) {
			t.Errorf("%s: got %v", name, err)
		}
	}

	wantError(t, record(mine.claim(typeid.New("workload_instance", time.Now(), idbytes.New())),
		exited(0)), workloads.ErrWorkloadNotFound)

	const code, size = 3, 7

	result := exited(code)
	result.Stdout.Size, result.Stderr.Missing = size, true
	must(t, record(mine.claim(instance), result))

	want := fixture.read(ctx, t, instance)
	checkOutcome(t, want, size)

	// The same outcome again, and another one.
	must(t, record(mine.claim(instance), result))

	later := exited(0)
	later.StartedAt = atHour(first)
	must(t, record(mine.claim(instance), later))

	if got := fixture.read(ctx, t, instance); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	if taken := fixture.room(ctx, t, mine); taken != 1 {
		t.Errorf("the instance takes %d rooms, want 1", taken)
	}
}

func checkOutcome(t *testing.T, got workloads.Instance, size int64) {
	t.Helper()

	if got.State != workloads.InstanceClaimed || got.Outcome != workloads.OutcomeFailed ||
		got.ExitCode == nil || *got.ExitCode != 3 || !got.EndedAt.IsZero() {
		t.Errorf("got %s, %s %v, ended %s", got.State, got.Outcome, got.ExitCode, got.EndedAt)
	}

	if !got.StartedAt.Equal(atHour(second)) || !got.FinishedAt.Equal(atHour(third)) {
		t.Errorf("got the times %s and %s", got.StartedAt, got.FinishedAt)
	}

	checkExpected(t, got, size)
}

// checkExpected looks at the streams of an instance with an outcome that misses
// something of standard error.
func checkExpected(t *testing.T, got workloads.Instance, size int64) {
	t.Helper()

	if got.Stdout.Expected == nil || *got.Stdout.Expected != size || got.Stdout.Sealed ||
		got.Stderr.State() != workloads.StreamMissing || !got.OutputMissing {
		t.Errorf("got the streams %+v and %+v", got.Stdout, got.Stderr)
	}
}
