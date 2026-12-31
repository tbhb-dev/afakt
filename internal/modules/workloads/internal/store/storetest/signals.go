// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// The signal of the first stop travels to the worker, and a shorter stop keeps it.
func checkStopSignal(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.claimed(ctx, t, mine)

	for _, stop := range []struct {
		signal workloads.Signal
		grace  time.Duration
		want   time.Duration
	}{
		{workloads.Interrupt, 10 * time.Second, 10 * time.Second},
		{workloads.Terminate, 20 * time.Second, 10 * time.Second},
		{workloads.Terminate, 0, 0},
	} {
		must(t, fixture.records.Signal(
			ctx, defaultProject, fixture.parents[instance], instance, stop.signal, stop.grace,
		))

		got := fixture.answer(ctx, t, mine).Stops
		if len(got) != 1 || got[0].Signal != workloads.Interrupt || got[0].Grace != stop.want ||
			got[0].Number != fixture.control(ctx, t, mine) {
			t.Errorf("after %s with %s: %+v", stop.signal, stop.grace, got)
		}
	}
}

// The server watches the clients of the instances that have one, until they end
// or get a stop.
func checkAttended(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	instance := fixture.instance(ctx, t)
	_, err := fixture.database.ExecContext(
		ctx,
		"UPDATE workload_instances SET is_attended=TRUE WHERE id=$1",
		fixture.key("workload_instance", instance),
	)
	must(t, err)

	if got := attended(t, fixture); !slices.Contains(got, instance) {
		t.Errorf("attended: %q", got)
	}

	_, err = fixture.stop(ctx, instance, 0)
	must(t, err)

	if got := attended(t, fixture); slices.Contains(got, instance) {
		t.Errorf("a stopped instance is still attended: %q", got)
	}
}

// attended is the instances whose clients the server watches.
func attended(t *testing.T, fixture *lifecycle) []string {
	t.Helper()

	open, err := fixture.records.ListAttended(t.Context())
	must(t, err)

	ids := make([]string, 0, len(open))
	for _, instance := range open {
		ids = append(ids, instance.ID)
	}

	return ids
}
