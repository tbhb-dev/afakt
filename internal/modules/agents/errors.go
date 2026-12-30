// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents

// Error is what can go wrong with a launch.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrInvalidLaunch is a launch with a field outside its limit.
	ErrInvalidLaunch Error = "invalid agent launch"
	// ErrPromptTooLarge is a launch with a prompt over its harness's limit.
	ErrPromptTooLarge Error = "the prompt is over 256 KiB, or 184 KiB for agy"
	// ErrUnsupportedRepository means that the server can't read the launch's commit.
	ErrUnsupportedRepository Error = "can't use the repository"
	// ErrLaunchUnacknowledged means that a launch may have started, but nothing confirmed it.
	ErrLaunchUnacknowledged Error = "launch start was not acknowledged"
	// ErrLaunchPending means that a launch still ran when the wait for its result ended.
	ErrLaunchPending Error = "the launch is still running"
	// ErrLaunchNotFound means that nothing knows such a launch.
	ErrLaunchNotFound Error = "no such agent launch"
	// ErrLaunchUnavailable means that a read of a launch got no answer.
	ErrLaunchUnavailable Error = "the agent launch can't be read now"
	// ErrLaunchNotTaken means that a launch ended before a worker could have got it.
	ErrLaunchNotTaken Error = "no worker took the launch"
	// ErrLaunchOverran means that a launch reached its time limit.
	ErrLaunchOverran Error = "the launch took too long"
	// ErrLaunchSilent means that the worker of a launch stopped reporting.
	ErrLaunchSilent Error = "the launch's worker went silent"
	// ErrLaunchFailed means that a launch ended without a result for another reason.
	ErrLaunchFailed Error = "the launch failed"
	// ErrLaunchUnreadable means that a launch ended with something other than a result.
	ErrLaunchUnreadable Error = "the launch's result isn't one"
)

// FieldError is an [ErrInvalidLaunch] about one field.
type FieldError struct{ Field string }

func (e *FieldError) Error() string { return string(ErrInvalidLaunch) + ": " + e.Field }

func (e *FieldError) Unwrap() error { return ErrInvalidLaunch }
