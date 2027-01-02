// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/agents"

// TurnState is where one prompted Agent Client Protocol (ACP) turn is.
type TurnState string

// The states of an ACP turn. Completed, Cancelled, Interrupted, and Failed are terminal.
const (
	TurnDelivering  TurnState = "delivering"
	TurnRunning     TurnState = "running"
	TurnCancelling  TurnState = "cancelling"
	TurnCompleted   TurnState = "completed"
	TurnCancelled   TurnState = "cancelled"
	TurnInterrupted TurnState = "interrupted"
	TurnFailed      TurnState = "failed"

	// ErrUnknownTurnState reports a turn state read from storage that isn't known.
	ErrUnknownTurnState agents.Error = "unknown turn state"
	// ErrTurnTransition reports a turn state change that the lifecycle forbids.
	ErrTurnTransition agents.Error = "turn state transition not allowed"
)

// TurnStates returns every known ACP turn state.
func TurnStates() []TurnState {
	return []TurnState{
		TurnDelivering, TurnRunning, TurnCancelling,
		TurnCompleted, TurnCancelled, TurnInterrupted, TurnFailed,
	}
}

// ParseTurnState validates a turn state read from storage.
func ParseTurnState(raw string) (TurnState, error) {
	state := TurnState(raw)
	if state == TurnDelivering || state == TurnRunning ||
		state == TurnCancelling || state.Terminal() {
		return state, nil
	}

	return "", ErrUnknownTurnState
}

// Terminal reports whether a turn in s can make no further change.
func (s TurnState) Terminal() bool {
	return s == TurnCompleted || s == TurnCancelled || s == TurnInterrupted || s == TurnFailed
}

// Allows reports whether a turn in s may move to next.
func (s TurnState) Allows(next TurnState) bool {
	switch s {
	case TurnDelivering:
		return next == TurnRunning || next == TurnCancelling || next.Terminal()
	case TurnRunning:
		return next == TurnCancelling || next.Terminal()
	case TurnCancelling:
		return next.Terminal()
	case TurnCompleted, TurnCancelled, TurnInterrupted, TurnFailed:
		return false
	default:
		return false
	}
}

// Transition validates a turn state change from s to next. It returns
// [ErrUnknownTurnState] if either state isn't known and [ErrTurnTransition] if the
// change isn't allowed.
func (s TurnState) Transition(next TurnState) (TurnState, error) {
	_, fromErr := ParseTurnState(string(s))
	_, nextErr := ParseTurnState(string(next))

	if fromErr != nil || nextErr != nil {
		return "", ErrUnknownTurnState
	}

	if !s.Allows(next) {
		return "", ErrTurnTransition
	}

	return next, nil
}
