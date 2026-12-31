// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Unwanted says whether a workload that hasn't been terminated is to be deleted
// once it has no open instance: somebody has asked for that, or it was created so.
func Unwanted(workload workloads.WorkloadRecord) bool {
	return workload.State != workloads.WorkloadTerminated &&
		(!workload.TerminationRequestedAt.IsZero() || workload.Spec.DeleteWhenEnded())
}

// RequestDeletion marks a workload that's to be deleted, which also closes it to
// claims, and says whether that changes it. It forgets which files an earlier try
// has left. A terminated workload stays as it is. A lost one keeps its state until
// [Release], because it has ended.
func RequestDeletion(
	workload workloads.WorkloadRecord, now time.Time,
) (workloads.WorkloadRecord, bool) {
	if workload.State == workloads.WorkloadTerminated {
		return workload, false
	}

	if workload.TerminationRequestedAt.IsZero() {
		workload.TerminationRequestedAt = now
	}

	if workload.State != workloads.WorkloadLost {
		workload.State = workloads.WorkloadTerminating
	}

	var none workloads.FilesLeft

	workload.FilesLeft = none

	return workload, true
}

// Release says what becomes of an unwanted workload that has no open instance, and
// whether that changes it. holder is the worker that has claimed it and that nobody
// has removed. Its files are there, so the workload is terminated only once that
// worker says so. Without a holder, it's terminated at once. reserver is then a
// worker that had a reservation without a claim, which can have a folder for it and
// gets the deletion too. Either ID can be empty. One deletion that's still out stays.
func Release(
	workload workloads.WorkloadRecord, holder, reserver string, now time.Time,
) (workloads.WorkloadRecord, bool) {
	if workload.State == workloads.WorkloadTerminated || workload.DeletionWorkerID != "" {
		return workload, false
	}

	if holder != "" {
		workload.DeletionWorkerID = holder

		return workload, true
	}

	workload.DeletionWorkerID = reserver

	return terminate(workload, now), true
}

// Abandon terminates an unwanted workload whose worker is removed, so that nobody
// can say anymore what became of its files. A worker that has claimed it stays in
// DeletionWorkerID, as the one that never said so: see
// [workloads.WorkloadRecord.AbandonedBy].
func Abandon(workload workloads.WorkloadRecord, now time.Time) workloads.WorkloadRecord {
	workload.DeletionWorkerID, workload.DeletionControl = workload.WorkerID, 0

	return terminate(workload, now)
}

// ConfirmDeletion takes a worker's word about a deletion, and says whether it
// counts: it has to come from the worker of the deletion that's out, with its
// number. Without files left, the workload is terminated. With some, it stays as it
// is until somebody asks again.
func ConfirmDeletion(
	workload workloads.WorkloadRecord, report workloads.DeletionReport, now time.Time,
) (workloads.WorkloadRecord, bool) {
	if workload.DeletionWorkerID != report.WorkerID || workload.DeletionControl != report.Number {
		return workload, false
	}

	workload.DeletionWorkerID, workload.DeletionControl = "", 0

	switch {
	case workload.State == workloads.WorkloadTerminated:
	case report.Left != nil:
		workload.FilesLeft = *report.Left
	default:
		workload = terminate(workload, now)
	}

	return workload, true
}

func terminate(workload workloads.WorkloadRecord, now time.Time) workloads.WorkloadRecord {
	workload.State, workload.TerminatedAt = workloads.WorkloadTerminated, now
	if workload.EndedAt.IsZero() {
		workload.EndedAt = now
	}

	return workload
}
