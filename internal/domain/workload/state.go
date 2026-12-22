// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"errors"
	"slices"
)

// Workload states. Provisioning is shared with the lease lifecycle.
const (
	Created   State = "created" // The workload holds a lease and awaits startup.
	Idle      State = "idle"
	Busy      State = "busy"
	Exited    State = "exited" // Main containers have finished and the lease remains held.
	Releasing State = "releasing"
	Released  State = "released"
	Lost      State = "lost"
)

// transitions lists every permitted change of workload state. Released and
// Lost are terminal. Created and Exited retain their lease until release.
var transitions = map[State][]State{ //nolint:gochecknoglobals,exhaustive // Tests share the workload state table.
	Created:      {Provisioning, Releasing, Lost},
	Provisioning: {Idle, Releasing, Lost},
	Idle:         {Busy, Exited, Releasing, Lost},
	Busy:         {Idle, Exited, Releasing, Lost},
	Exited:       {Releasing, Lost},
	Releasing:    {Released, Lost},
	Released:     {},
	Lost:         {},
}

// ErrTransition indicates a rejected workload state change.
var ErrTransition = errors.New("invalid workload state transition")

// Transition returns a copy of the workload and preserves it on rejection.
func (w Workload) Transition(next State) (Workload, error) {
	if !slices.Contains(transitions[w.State], next) {
		return w, ErrTransition
	}

	w.State = next

	return w, nil
}
