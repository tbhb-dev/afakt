// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"errors"
	"maps"
	"slices"
)

// State describes a workload lifecycle step.
type State string

// Workload states.
const (
	WorkloadProvisioning State = "provisioning" // The VM is being claimed and booted.
	Created              State = "created"      // The VM is up and its containers await startup.
	Idle                 State = "idle"
	Busy                 State = "busy"
	Exited               State = "exited" // Main containers have finished and the lease remains held.
	WorkloadTerminating  State = "terminating"
	WorkloadTerminated   State = "terminated"
	Lost                 State = "lost"
)

// transitions lists every permitted change of workload state. WorkloadTerminated and
// Lost are terminal. Created and Exited retain their lease until termination.
var transitions = map[State][]State{ //nolint:gochecknoglobals // Allowed workload transitions.
	WorkloadProvisioning: {Created, Idle, Busy, WorkloadTerminating, Lost},
	Created:              {Idle, WorkloadTerminating, Lost},
	Idle:                 {Busy, Exited, WorkloadTerminating, Lost},
	Busy:                 {Idle, Exited, WorkloadTerminating, Lost},
	Exited:               {Idle, WorkloadTerminating, Lost},
	WorkloadTerminating:  {WorkloadTerminated, Lost},
	WorkloadTerminated:   {},
	Lost:                 {},
}

// States returns the closed set of workload states in lexical order.
func States() []State { return slices.Sorted(maps.Keys(transitions)) }

// ErrTransition indicates a rejected workload state change.
var ErrTransition = errors.New("invalid workload state transition")

// ErrStaleGeneration indicates a change from an older lease generation.
var ErrStaleGeneration = errors.New("stale workload generation")

// Transition applies a state change under the supplied generation.
// Rejected changes preserve both state and generation.
func (w Workload) Transition(next State, generation uint64) (Workload, error) {
	if generation < w.Generation {
		return w, ErrStaleGeneration
	}

	if !slices.Contains(transitions[w.State], next) {
		return w, ErrTransition
	}

	w.State = next
	w.Generation = generation

	return w, nil
}
