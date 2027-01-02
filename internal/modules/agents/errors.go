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
	// ErrLaunchUnacknowledged means that a launch may have started, but nothing confirmed it.
	ErrLaunchUnacknowledged Error = "launch start was not acknowledged"
	// ErrLaunchPending means that a launch still ran when the wait for its result ended.
	ErrLaunchPending Error = "the launch is still running"
	// ErrLaunchNotFound means that no launch has such an ID.
	ErrLaunchNotFound Error = "no such agent launch"
	// ErrNoRepository means that a launch's workspace has no repository, so no patch.
	ErrNoRepository Error = "the launch's workspace has no repository"
	// ErrPatchPending means that a launch still runs, so it has no patch yet.
	ErrPatchPending Error = "the launch still runs, so it has no patch yet"
	// ErrPatchTooLarge means that a launch's patch was over the limit.
	ErrPatchTooLarge Error = "the launch has no patch (PatchTooLarge): it was over 8 MiB"
	// ErrPatchMissing means that a launch ended, and no whole patch arrived.
	ErrPatchMissing Error = "the launch has no patch (PatchMissing): no whole patch arrived"
	// ErrPatchLost means that a launch is lost, so it has no patch.
	ErrPatchLost Error = "the launch has no patch (Lost): nobody can tell how the run ended"
	// ErrIdempotencyConflict means that an Idempotency-Key was used for another request.
	ErrIdempotencyConflict Error = "the Idempotency-Key was used for a different request"
	// ErrSubmitKeyNotFound means that no active submit key matches the lookup.
	ErrSubmitKeyNotFound Error = "no such agent submit key"
)

// FieldError is an [ErrInvalidLaunch] about one field.
type FieldError struct {
	Field string
	// Detail says what's wrong with it, without its value. It can be empty.
	//exhaustruct:optional
	Detail string
}

func (e *FieldError) Error() string { return string(ErrInvalidLaunch) + ": " + e.Field }

func (e *FieldError) Unwrap() error { return ErrInvalidLaunch }
