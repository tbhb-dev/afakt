// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

// MayStillRun ends the reason of a run whose workload nobody has confirmed to be gone.
const MayStillRun = "-workload-may-still-run"

// The reasons of a run that didn't succeed. The manual and the API name them.
const (
	// NotTaken is the reason of a launch that no worker took in time.
	NotTaken              = "activity-not-started"
	InvalidLaunch         = "invalid-launch"
	WrongWorker           = "wrong-worker"
	RepositoryUnavailable = "repository-unavailable"
	RepositoryNotCopied   = "repository-not-copied"
	WorkloadNotStarted    = "workload-not-started"
	WorkloadNotRemoved    = "workload-not-removed"
	OutputTooLarge        = "output-too-large"
	HarnessFailed         = "harness-failed"
	TimeLimitReached      = "time-limit"
	ExitUnknown           = "exit-unknown"

	ResultInvalid    = "result-invalid" + MayStillRun
	ExecutionFailed  = "execution-failed" + MayStillRun
	HeartbeatTimeout = "heartbeat-timeout" + MayStillRun
	ExecutionTimeout = "execution-timeout" + MayStillRun
)
