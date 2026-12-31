// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Claimable says whether a workload takes a new claim. Only an active one does,
// and none that somebody wants to terminate.
func Claimable(workload workloads.WorkloadRecord) bool {
	return workload.Phase == workloads.WorkloadActive && workload.TerminationRequestedAt.IsZero()
}

// FinishWorkload returns the workload of an instance that has ended, with any
// outcome, and whether that changes it. Every workload is a one-off one, so the
// end of its instance finishes it. One that is past active stays as it is.
func FinishWorkload(
	workload workloads.WorkloadRecord, instance InstanceRecord,
) (workloads.WorkloadRecord, bool) {
	if instance.State != workloads.InstanceEnded || workload.Phase != workloads.WorkloadActive {
		return workload, false
	}

	workload.Phase = workloads.WorkloadFinished

	return workload, true
}

// ClaimInstance returns the instance and its workload after a new claim of a sender
// that [Hold]s the instance. control is the worker's next control number. The disks
// are on that worker from here on.
func ClaimInstance(
	instance InstanceRecord, workload workloads.WorkloadRecord, claim workloads.Claim,
	control int64, now time.Time,
) (InstanceRecord, workloads.WorkloadRecord) {
	if workload.FirstClaimedAt.IsZero() {
		workload.FirstClaimedAt = now
	}

	workload.WorkerID = claim.WorkerID

	instance.State, instance.ClaimedAt = workloads.InstanceClaimed, now
	instance.ClaimRun, instance.ClaimControl = claim.Run, control

	if instance.ActiveDeadline > 0 {
		instance.Deadline = now.Add(instance.ActiveDeadline)
	}

	return instance, workload
}
