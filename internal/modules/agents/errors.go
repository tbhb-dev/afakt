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
	// ErrLaunchNotFound means that no launch has such an ID.
	ErrLaunchNotFound Error = "no such agent launch"
	// ErrWorkloadInputUnsupported means that workloads can't yet give a workload the
	// standard input that holds a launch's prompt.
	ErrWorkloadInputUnsupported Error = "workloads can't give a workload an input yet"
)

// FieldError is an [ErrInvalidLaunch] about one field.
type FieldError struct{ Field string }

func (e *FieldError) Error() string { return string(ErrInvalidLaunch) + ": " + e.Field }

func (e *FieldError) Unwrap() error { return ErrInvalidLaunch }
