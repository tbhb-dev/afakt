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
		WorkloadProvisioning, Created, Idle, Busy, Exited, WorkloadTerminating, WorkloadTerminated,
		Lost, "requested", "running", "checkpointing", "", "unknown",
	}
	allowed := map[State][]State{
		WorkloadProvisioning: {Created, Idle, Busy, WorkloadTerminating, Lost},
		Created:              {Idle, WorkloadTerminating, Lost},
		Idle:                 {Busy, Exited, WorkloadTerminating, Lost},
		Busy:                 {Idle, Exited, WorkloadTerminating, Lost},
		Exited:               {Idle, WorkloadTerminating, Lost},
		WorkloadTerminating:  {WorkloadTerminated, Lost},
		WorkloadTerminated:   {},
		Lost:                 {},
	}

	var spec WorkloadSpec

	spec.ImageRef = "image"

	for _, from := range states {
		for _, target := range states {
			original := Workload{
				ID: workloadPrefix, WorkspaceID: "workspace", Generation: 2, State: from,
				Spec: spec,
			}

			got, err := original.Transition(target, original.Generation)
			want := original

			if slices.Contains(allowed[from], target) {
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

// Callers enumerate the states, so the set is complete and its order is fixed.
func TestStates(t *testing.T) {
	t.Parallel()

	want := []State{
		Busy, Created, Exited, Idle, Lost, WorkloadProvisioning,
		WorkloadTerminated, WorkloadTerminating,
	}

	got := States()
	if !slices.Equal(got, want) {
		t.Fatalf("states: got %v, want %v", got, want)
	}

	got[0] = "changed"

	if !slices.Equal(States(), want) {
		t.Error("a caller changed the states")
	}
}

func TestWorkloadOwner(t *testing.T) {
	t.Parallel()

	var resource Workload

	resource.ID = workloadPrefix
	resource.Generation = 2
	resource.State = Created

	want := Owner{WorkloadID: resource.ID, Generation: resource.Generation}

	if got := resource.Owner(); got != want {
		t.Errorf("owner: got %+v, want %+v", got, want)
	}
}

func TestNewWorkload(t *testing.T) {
	t.Parallel()

	var spec WorkloadSpec

	spec.ImageRef = "image"

	got := NewWorkload(workloadPrefix, "workspace", spec, 2)
	want := Workload{
		ID: workloadPrefix, WorkspaceID: "workspace", Spec: spec,
		State: WorkloadProvisioning, Generation: 2,
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("new workload: got %+v, want %+v", got, want)
	}
}

func TestWorkloadGeneration(t *testing.T) {
	t.Parallel()

	var spec WorkloadSpec

	original := NewWorkload(workloadPrefix, "workspace", spec, 2)
	current, err := original.Transition(Created, 3)

	want := original
	want.State = Created
	want.Generation = 3

	if err != nil || !reflect.DeepEqual(current, want) {
		t.Fatalf("advance: %+v, %v", current, err)
	}

	for _, generation := range []uint64{0, 2} {
		got, err := current.Transition(Idle, generation)
		if !errors.Is(err, ErrStaleGeneration) || !reflect.DeepEqual(got, current) {
			t.Errorf("stale generation %d: %+v, %v", generation, got, err)
		}
	}

	got, err := current.Transition(Busy, 4)
	if !errors.Is(err, ErrTransition) || !reflect.DeepEqual(got, current) {
		t.Errorf("invalid state under newer generation: %+v, %v", got, err)
	}

	got, err = current.Transition(Idle, current.Generation)

	want.State = Idle

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("current generation: %+v, %v", got, err)
	}
}
