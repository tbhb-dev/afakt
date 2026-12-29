// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import "time"

// The limits of a launch's working time, in seconds. A request that names none
// gets DefaultTimeLimit.
const (
	MinTimeLimit     = 60
	DefaultTimeLimit = 30 * 60
	MaxTimeLimit     = 2 * 60 * 60
)

// NotTaken is the reason of a launch that no worker took in time.
const NotTaken = "activity-not-started"

const (
	takeLimit = time.Hour // For a worker to take the launch, from its submission.
	// cleanupLimit covers the removal, which takes up to 30 seconds after the work, and the
	// look at what's left, which takes up to 5 more.
	cleanupLimit = time.Minute
	recordLimit  = time.Minute // For the workflow to record how the activity ended.
)

// Limits are the times that one launch gets.
type Limits struct {
	Work     time.Duration // For the run, with the boot and a repository's copy.
	Activity time.Duration // For the work and the cleanup after it.
	Wait     time.Duration // For a worker to take the launch. Zero means that no time is left.
	Workflow time.Duration // For the whole launch, from its submission.
}

// Limits returns the times of a valid launch, with passed gone since its submission.
func (l Launch) Limits(passed time.Duration) Limits {
	work := time.Duration(l.TimeLimitSeconds) * time.Second

	return Limits{
		Work: work, Activity: work + cleanupLimit, Wait: max(takeLimit-passed, 0),
		Workflow: takeLimit + work + cleanupLimit + recordLimit,
	}
}
