// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sandbox_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/sandbox"
)

func TestTransition(t *testing.T) {
	t.Parallel()

	const end = sandbox.Terminated

	actions := []sandbox.Action{
		sandbox.Provision,
		sandbox.Booted,
		sandbox.Checkpoint,
		sandbox.Release,
		sandbox.BootFailed,
		sandbox.Expire,
		sandbox.Revoke,
		sandbox.Crash,
		"unknown",
	}
	for _, row := range []struct {
		from sandbox.State
		want [9]sandbox.State
	}{
		{sandbox.Requested, [9]sandbox.State{sandbox.Provisioning, "", "", "", "", end, end, end, ""}},
		{sandbox.Provisioning, [9]sandbox.State{"", sandbox.Running, "", "", end, end, end, end, ""}},
		{sandbox.Running, [9]sandbox.State{"", "", sandbox.Checkpointing, end, "", end, end, end, ""}},
		{sandbox.Checkpointing, [9]sandbox.State{"", "", "", end, "", end, end, end, ""}},
		{sandbox.Terminated, [9]sandbox.State{}},
		{"unknown", [9]sandbox.State{}},
	} {
		for i, action := range actions {
			original := sandbox.Lease{ID: "lease", Generation: 1, State: row.from}
			got, err := original.Transition(action)

			want := row.want[i]
			if want == "" {
				if !errors.Is(
					err,
					sandbox.InvalidTransitionError{From: row.from, Action: action},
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
