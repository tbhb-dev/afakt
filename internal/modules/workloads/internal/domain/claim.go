// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Claimable says whether a workload takes a new claim. One that somebody wants
// to terminate takes none.
func Claimable(workload workloads.WorkloadRecord) bool {
	switch workload.State {
	case workloads.WorkloadTerminating, workloads.WorkloadTerminated,
		workloads.WorkloadLost, workloads.WorkloadQuarantined:
		return false
	case workloads.WorkloadWaiting, workloads.WorkloadProvisioning, workloads.WorkloadCreated,
		workloads.WorkloadRunning, workloads.WorkloadExited:
	}

	return workload.TerminationRequestedAt.IsZero()
}

// ClaimStart returns the start and its workload after a new claim of a sender
// that [Hold]s the start. control is the worker's next control number. The disks
// are on that worker from here on.
func ClaimStart(
	start StartRecord, workload workloads.WorkloadRecord, claim workloads.Claim,
	control int64, now time.Time,
) (StartRecord, workloads.WorkloadRecord) {
	if workload.FirstClaimedAt.IsZero() {
		workload.FirstClaimedAt = now
	}

	workload.WorkerID = claim.WorkerID

	if workload.State == workloads.WorkloadWaiting || workload.State == workloads.WorkloadExited {
		workload.State = workloads.WorkloadProvisioning
	}

	start.State, start.ClaimedAt = workloads.StartClaimed, now
	start.ClaimRun, start.ClaimControl = claim.Run, control

	if start.ActiveDeadline > 0 {
		start.Deadline = now.Add(start.ActiveDeadline)
	}

	return start, workload
}
