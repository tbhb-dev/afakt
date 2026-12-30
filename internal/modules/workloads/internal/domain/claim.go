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

// RunWorkload returns the workload of a claimed start whose worker reports that
// its main process runs, and whether that changes it. An entry with another
// reservation says nothing, and a workload that has exited or is past running
// stays as it is.
func RunWorkload(
	workload workloads.WorkloadRecord, start StartRecord, entry workloads.StartReport,
) (workloads.WorkloadRecord, bool) {
	if start.State != workloads.StartClaimed || entry.Reservation != start.Reservation ||
		entry.Phase != workloads.PhaseRunning {
		return workload, false
	}

	switch workload.State {
	case workloads.WorkloadWaiting, workloads.WorkloadProvisioning, workloads.WorkloadCreated:
		workload.State = workloads.WorkloadRunning

		return workload, true
	case workloads.WorkloadRunning, workloads.WorkloadExited, workloads.WorkloadTerminating,
		workloads.WorkloadTerminated, workloads.WorkloadQuarantined, workloads.WorkloadLost:
	}

	return workload, false
}

// ExitWorkload returns the workload of a start that has ended, with any outcome,
// and whether that changes it. A new claim takes an exited workload back to
// provisioning. One that is terminating, terminated, quarantined or lost stays
// as it is.
func ExitWorkload(
	workload workloads.WorkloadRecord, start StartRecord,
) (workloads.WorkloadRecord, bool) {
	if start.State != workloads.StartEnded {
		return workload, false
	}

	switch workload.State {
	case workloads.WorkloadWaiting, workloads.WorkloadProvisioning, workloads.WorkloadCreated,
		workloads.WorkloadRunning:
		workload.State = workloads.WorkloadExited

		return workload, true
	case workloads.WorkloadExited, workloads.WorkloadTerminating, workloads.WorkloadTerminated,
		workloads.WorkloadQuarantined, workloads.WorkloadLost:
	}

	return workload, false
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
