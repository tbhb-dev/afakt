// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

// Lease tracks the lifetime of one workload.
type Lease struct {
	Generation uint64
	ID         string
	State      LeaseState
}

// LeaseState describes a lease lifecycle step.
type LeaseState string

// Lease states in lifecycle order.
const (
	Requested     LeaseState = "requested"
	Provisioning  LeaseState = "provisioning"
	Running       LeaseState = "running"
	Checkpointing LeaseState = "checkpointing"
	Terminated    LeaseState = "terminated"
)

// Action requests a change of lease state.
type Action string

// Lease actions.
const (
	Provision      Action = "provision"
	Booted         Action = "booted"
	Checkpoint     Action = "checkpoint"
	TerminateLease Action = "terminate"
	BootFailed     Action = "boot failed"
	Expire         Action = "expire"
	Revoke         Action = "revoke"
	Crash          Action = "crash"
)

// InvalidTransitionError identifies a rejected action.
type InvalidTransitionError struct {
	From   LeaseState
	Action Action
}

func (e InvalidTransitionError) Error() string {
	return "cannot " + string(e.Action) + " from " + string(e.From)
}

// Transition returns the unchanged lease on rejection. Termination can skip checkpointing.
func (l Lease) Transition(action Action) (Lease, error) {
	switch {
	case l.State == Requested && action == Provision:
		l.State = Provisioning
	case l.State == Provisioning && action == Booted:
		l.State = Running
	case l.State == Running && action == Checkpoint:
		l.State = Checkpointing
	case l.ends(action):
		l.State = Terminated
	default:
		return l, InvalidTransitionError{l.State, action}
	}

	return l, nil
}

func (s LeaseState) active() bool {
	return s == Requested || s == Provisioning || s == Running || s == Checkpointing
}

func (l Lease) ends(action Action) bool {
	return l.State == Provisioning && action == BootFailed ||
		(l.State == Running || l.State == Checkpointing) && action == TerminateLease ||
		l.State.active() && (action == Expire || action == Revoke || action == Crash)
}
