// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// claim is the worker's claim of a start, with its current run.
func (member *testWorker) claim(start string) worker.Claim {
	return worker.Claim{
		StartID: start, WorkerID: member.id, Run: uint64(max(member.report.Run, 0)),
		Reservation: claimNumber,
	}
}

// room counts the starts that take room on a worker.
func (l *lifecycle) room(ctx context.Context, t *testing.T, member *testWorker) int {
	t.Helper()

	var taken int

	must(t, l.database.QueryRowContext(ctx, `SELECT count(*) FROM workload_starts
		WHERE worker_id=$1 AND state IN ('reserved', 'claimed')`, member.key).Scan(&taken))

	return taken
}

// exited is the result of a main process that ran and exited.
func exited(code int) worker.Result {
	return worker.Result{
		ExitCode: new(code), Reason: "", StartedAt: atHour(second), FinishedAt: atHour(third),
		Stdout: worker.ResultStream{Size: 0, Missing: false},
		Stderr: worker.ResultStream{Size: 0, Missing: false},
	}
}

// notHeld returns claims that don't hold a claimed start of the worker: each has
// one value that's wrong.
func notHeld(mine, other *testWorker, start, waiting string) map[string]worker.Claim {
	change := func(alter func(*worker.Claim)) worker.Claim {
		claim := mine.claim(start)
		alter(&claim)

		return claim
	}

	return map[string]worker.Claim{
		"a foreign worker": change(func(c *worker.Claim) {
			c.WorkerID, c.Run = other.id, uint64(max(other.report.Run, 0))
		}),
		"an unknown worker": change(func(c *worker.Claim) {
			c.WorkerID = typeid.New("worker", time.Now(), idbytes.New())
		}),
		"an old run":             change(func(c *worker.Claim) { c.Run-- }),
		"a later run":            change(func(c *worker.Claim) { c.Run++ }),
		"a wrong reservation":    change(func(c *worker.Claim) { c.Reservation++ }),
		"a start before a claim": change(func(c *worker.Claim) { c.StartID = waiting }),
	}
}

// Only the worker with the matching claim says how a start's main process ended.
// The first outcome stays, shows at once, and the start keeps its room.
func checkOutcomes(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	start, waiting := fixture.claimed(ctx, t, mine), fixture.start(ctx, t)

	record := func(claim worker.Claim, result worker.Result) error {
		return fixture.records.RecordOutcome(ctx,
			worker.OutcomeReport{Claim: claim, Result: result})
	}

	for name, claim := range notHeld(mine, other, start, waiting) {
		err := record(claim, exited(0))
		if !errors.Is(err, worker.ErrClaimRefused) {
			t.Errorf("%s: got %v", name, err)
		}
	}

	wantError(t, record(mine.claim(typeid.New("workload_start", time.Now(), idbytes.New())),
		exited(0)), workload.ErrNotFound)

	const code, size = 3, 7

	result := exited(code)
	result.Stdout.Size, result.Stderr.Missing = size, true
	must(t, record(mine.claim(start), result))

	want := fixture.read(ctx, t, start)
	checkOutcome(t, want, size)

	// The same outcome again, and another one.
	must(t, record(mine.claim(start), result))

	later := exited(0)
	later.StartedAt = atHour(first)
	must(t, record(mine.claim(start), later))

	if got := fixture.read(ctx, t, start); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	if taken := fixture.room(ctx, t, mine); taken != 1 {
		t.Errorf("the start takes %d rooms, want 1", taken)
	}
}

func checkOutcome(t *testing.T, got workload.Start, size int64) {
	t.Helper()

	if got.State != workload.StartClaimed || got.Outcome != workload.Failed ||
		got.ExitCode == nil || *got.ExitCode != 3 || !got.EndedAt.IsZero() {
		t.Errorf("got %s, %s %v, ended %s", got.State, got.Outcome, got.ExitCode, got.EndedAt)
	}

	if !got.StartedAt.Equal(atHour(second)) || !got.FinishedAt.Equal(atHour(third)) {
		t.Errorf("got the times %s and %s", got.StartedAt, got.FinishedAt)
	}

	checkExpected(t, got, size)
}

// checkExpected looks at the streams of a start with an outcome that misses
// something of standard error.
func checkExpected(t *testing.T, got workload.Start, size int64) {
	t.Helper()

	if got.Stdout.Expected == nil || *got.Stdout.Expected != size || got.Stdout.Sealed ||
		got.Stderr.State() != workload.StreamMissing || !got.OutputMissing {
		t.Errorf("got the streams %+v and %+v", got.Stdout, got.Stderr)
	}
}
