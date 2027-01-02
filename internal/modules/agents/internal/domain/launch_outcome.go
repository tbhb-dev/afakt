// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/workloads"

// MayStillRun ends the reason of a run whose workload nobody has confirmed to be gone.
const MayStillRun = "-workload-may-still-run"

// The reasons of a run that didn't succeed. The manual and the API name them.
const (
	// NotTaken is the reason of a launch that no worker took in time.
	NotTaken           = "activity-not-started"
	WorkloadNotStarted = "workload-not-started"
	WorkloadNotRemoved = "workload-not-removed"
	OutputTooLarge     = "output-too-large"
	// OutputMissing is the reason of a run whose answer didn't all reach the server.
	OutputMissing = "output-missing"
	// AnswerMissing is the reason of a run that ended without an error and has a blank
	// answer.
	AnswerMissing    = "answer-missing"
	HarnessFailed    = "harness-failed"
	TimeLimitReached = "time-limit"
	ExitUnknown      = "exit-unknown"
	// PatchTooLarge and PatchMissing are the reasons of a run whose harness succeeded
	// and whose repository has no whole patch.
	PatchTooLarge = string(workloads.PatchTooLarge)
	PatchMissing  = string(workloads.PatchMissing)
)

// The refusals of afakt's private image that another try can't get past.
const (
	ImageAccessMissing     = "image-token-missing"
	ImageAccessRefused     = "image-token-refused"
	ImageNotFound          = "image-not-found"
	ImageProcessorMismatch = "image-processor-mismatch"
)
