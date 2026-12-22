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
		for _, target := range states {
			original := Workload{
				ID: "workload", WorkspaceID: "workspace", Generation: 2, State: from,
				Spec: WorkloadSpec{},
			}
			original.Spec.ImageRef = "image"

			got, err := original.Transition(target)
			want := original

			if slices.Contains(transitions[from], target) {
				want.State = target
				if err != nil {
					t.Errorf("%s to %s: %v", from, target, err)
				}
			} else if !errors.Is(err, ErrTransition) {
				t.Errorf("%s to %s: got %v, want %v", from, target, err, ErrTransition)
			}

			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s to %s: got %+v, want %+v", from, target, got, want)
			}
		}
	}
}

func TestWorkloadOwner(t *testing.T) {
	t.Parallel()

	w := Workload{ID: "workload", WorkspaceID: "workspace", Generation: 2, State: Created, Spec: WorkloadSpec{}}
	want := Owner{WorkloadID: w.ID, Generation: w.Generation}

	if got := w.Owner(); got != want {
		t.Errorf("owner: got %+v, want %+v", got, want)
	}
}
