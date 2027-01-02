// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/agents"

// MessageState is where one stored message of a task or conversation is.
type MessageState string

// The states of an agent message. Answered, Interrupted, Failed, DeliveryUnknown, and
// Refused are terminal.
const (
	MessageQueued          MessageState = "queued"
	MessageDelivering      MessageState = "delivering"
	MessageDelivered       MessageState = "delivered"
	MessageAnswered        MessageState = "answered"
	MessageInterrupted     MessageState = "interrupted"
	MessageFailed          MessageState = "failed"
	MessageDeliveryUnknown MessageState = "delivery-unknown"
	MessageRefused         MessageState = "refused"

	// ErrUnknownMessageState reports a message state read from storage that isn't known.
	ErrUnknownMessageState agents.Error = "unknown message state"
	// ErrMessageTransition reports a message state change that the lifecycle forbids.
	ErrMessageTransition agents.Error = "message state transition not allowed"
)

// MessageStates returns every known agent message state.
func MessageStates() []MessageState {
	return []MessageState{
		MessageQueued, MessageDelivering, MessageDelivered, MessageAnswered,
		MessageInterrupted, MessageFailed, MessageDeliveryUnknown, MessageRefused,
	}
}

// ParseMessageState validates a message state read from storage.
func ParseMessageState(raw string) (MessageState, error) {
	state := MessageState(raw)
	if state == MessageQueued || state == MessageDelivering ||
		state == MessageDelivered || state.Terminal() {
		return state, nil
	}

	return "", ErrUnknownMessageState
}

// Terminal reports whether a message in s can make no further change.
func (s MessageState) Terminal() bool {
	return s == MessageAnswered || s == MessageInterrupted || s == MessageFailed ||
		s == MessageDeliveryUnknown || s == MessageRefused
}

// Allows reports whether a message in s may move to next. A message in Delivering must
// confirm receipt by moving to Delivered before it can become Answered, Interrupted, or
// Failed; without confirmed receipt, a turn end moves it to DeliveryUnknown.
func (s MessageState) Allows(next MessageState) bool {
	switch s {
	case MessageQueued:
		return next == MessageDelivering || next == MessageRefused
	case MessageDelivering:
		return next == MessageDelivered || next == MessageDeliveryUnknown
	case MessageDelivered:
		return next == MessageAnswered || next == MessageInterrupted || next == MessageFailed
	case MessageAnswered, MessageInterrupted, MessageFailed,
		MessageDeliveryUnknown, MessageRefused:
		return false
	default:
		return false
	}
}

// Transition validates a message state change from s to next. It returns
// [ErrUnknownMessageState] if either state isn't known and [ErrMessageTransition] if the
// change isn't allowed.
func (s MessageState) Transition(next MessageState) (MessageState, error) {
	_, fromErr := ParseMessageState(string(s))
	_, nextErr := ParseMessageState(string(next))

	if fromErr != nil || nextErr != nil {
		return "", ErrUnknownMessageState
	}

	if !s.Allows(next) {
		return "", ErrMessageTransition
	}

	return next, nil
}
