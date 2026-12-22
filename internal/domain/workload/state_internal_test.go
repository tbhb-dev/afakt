// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestWorkloadTransition(t *testing.T) {
	t.Parallel()

	states := []State{
		Created, Provisioning, Idle, Busy, Exited, Releasing, Released, Lost,
		Requested, Running, Checkpointing, Terminated, "", "unknown",
	}
	for _, from := range states {
		for _, to := range states {
			original := Workload{ID: "workload", WorkspaceID: "workspace", Generation: 2, State: from}
			got, err := original.Transition(to)
			want := original

			if slices.Contains(transitions[from], to) {
				want.State = to
				if err != nil {
					t.Errorf("%s to %s: %v", from, to, err)
				}
			} else if !errors.Is(err, ErrTransition) {
				t.Errorf("%s to %s: got %v, want %v", from, to, err, ErrTransition)
			}

			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s to %s: got %+v, want %+v", from, to, got, want)
			}
		}
	}
}
