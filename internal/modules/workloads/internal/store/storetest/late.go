// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// An instance that ends while a part is on its way takes no more of it, and a removed
// worker sends none.
func checkLateOutput(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.claimed(ctx, t, mine)
	claim := mine.claim(instance)

	// The part is admitted, and the instance ends before its commit.
	var ended error

	fixture.objects.hold(func() { ended = fixture.end(ctx, claim, exited(0)) })

	err := fixture.output(ctx, claim, workloads.Stdout, 0, []byte("too late"))
	wantError(t, err, workloads.ErrOutputRefused)
	must(t, ended)

	got := fixture.read(ctx, t, instance)
	if got.State != workloads.InstanceEnded || got.Stdout.Size != 0 {
		t.Errorf("got %s with %d bytes", got.State, got.Stdout.Size)
	}

	checkRemovedWorker(t, fixture, mine)
}

func checkRemovedWorker(t *testing.T, fixture *lifecycle, mine *testWorker) {
	t.Helper()

	ctx := t.Context()
	instance := fixture.claimed(ctx, t, mine)
	claim := mine.claim(instance)

	_, err := fixture.database.ExecContext(ctx,
		"UPDATE workers SET removed_at=updated_at WHERE id=$1", mine.key)
	must(t, err)

	err = fixture.output(ctx, claim, workloads.Stdout, 0, []byte("gone"))
	wantError(t, err, workloads.ErrOutputRefused)

	// Nothing else that it says counts either.
	wantError(t, fixture.record(ctx, claim, exited(0)), workloads.ErrClaimRefused)
	wantError(t, fixture.end(ctx, claim, exited(0)), workloads.ErrClaimRefused)

	if got := fixture.read(ctx, t, instance); got.Stdout.Size != 0 || got.Outcome != "" {
		t.Errorf("a removed worker changed the instance: %+v", got)
	}
}
