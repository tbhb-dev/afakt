// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// A start that ends while a part is on its way takes no more of it, and a removed
// worker sends none.
func checkLateOutput(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start := fixture.claimed(ctx, t, mine)
	claim := mine.claim(start)

	// The part is admitted, and the start ends before its commit.
	var ended error

	fixture.objects.hold(func() { ended = fixture.end(ctx, claim, exited(0)) })

	err := fixture.output(ctx, claim, workload.Stdout, 0, []byte("too late"))
	wantError(t, err, workload.ErrOutputRefused)
	must(t, ended)

	got := fixture.read(ctx, t, start)
	if got.State != workload.StartEnded || got.Stdout.Size != 0 {
		t.Errorf("got %s with %d bytes", got.State, got.Stdout.Size)
	}

	checkRemovedWorker(t, fixture, mine)
}

func checkRemovedWorker(t *testing.T, fixture *lifecycle, mine *testWorker) {
	t.Helper()

	ctx := t.Context()
	start := fixture.claimed(ctx, t, mine)
	claim := mine.claim(start)

	_, err := fixture.database.ExecContext(ctx,
		"UPDATE workers SET removed_at=updated_at WHERE id=$1", mine.key)
	must(t, err)

	err = fixture.output(ctx, claim, workload.Stdout, 0, []byte("gone"))
	wantError(t, err, workload.ErrOutputRefused)

	// Nothing else that it says counts either.
	wantError(t, fixture.record(ctx, claim, exited(0)), worker.ErrClaimRefused)
	wantError(t, fixture.end(ctx, claim, exited(0)), worker.ErrClaimRefused)

	if got := fixture.read(ctx, t, start); got.Stdout.Size != 0 || got.Outcome != "" {
		t.Errorf("a removed worker changed the start: %+v", got)
	}
}
