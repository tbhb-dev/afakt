// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestTransition(t *testing.T) {
	t.Parallel()

	const end = workload.Terminated

	actions := []workload.Action{
		workload.Provision,
		workload.Booted,
		workload.Checkpoint,
		workload.TerminateLease,
		workload.BootFailed,
		workload.Expire,
		workload.Revoke,
		workload.Crash,
		"unknown",
	}
	for _, row := range []struct {
		from workload.LeaseState
		want [9]workload.LeaseState
	}{
		{workload.Requested, [9]workload.LeaseState{workload.Provisioning, "", "", "", "", end, end, end, ""}},
		{workload.Provisioning, [9]workload.LeaseState{"", workload.Running, "", "", end, end, end, end, ""}},
		{workload.Running, [9]workload.LeaseState{"", "", workload.Checkpointing, end, "", end, end, end, ""}},
		{workload.Checkpointing, [9]workload.LeaseState{"", "", "", end, "", end, end, end, ""}},
		{workload.Terminated, [9]workload.LeaseState{}},
		{"unknown", [9]workload.LeaseState{}},
	} {
		for i, action := range actions {
			original := workload.Lease{ID: "lease", Generation: 1, State: row.from}
			got, err := original.Transition(action)

			want := row.want[i]
			if want == "" {
				if !errors.Is(
					err,
					workload.InvalidTransitionError{From: row.from, Action: action},
				) ||
					got != original {
					t.Errorf("%s %s: got %v, %v", row.from, action, got, err)
				}
			} else if err != nil || got.State != want || got.ID != original.ID || got.Generation != original.Generation {
				t.Errorf("%s %s: got %v, %v, want %s", row.from, action, got, err, want)
			}
		}
	}
}

func TestInvalidTransitionError(t *testing.T) {
	t.Parallel()

	var lease workload.Lease

	lease.State = workload.Terminated

	_, err := lease.Transition(workload.Booted)
	if err == nil || err.Error() != "cannot booted from terminated" {
		t.Fatalf("got %v", err)
	}
}
