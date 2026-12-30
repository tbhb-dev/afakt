// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Reservable checks a candidate again under the workload and start locks.
func Reservable(
	workload workloads.WorkloadRecord, start StartRecord, workerID string, now time.Time,
) bool {
	ready := start.State == workloads.StartWaiting ||
		start.State == workloads.StartWithdrawn && !start.RetryAfter.After(now)

	return ready && start.StopRequestedAt.IsZero() && Claimable(workload) &&
		(workload.WorkerID == "" || workload.WorkerID == workerID)
}

// Reserve binds the start to the worker with a new reservation and control
// number. A retry keeps its original place in the queue and refusal history.
func Reserve(
	workload workloads.WorkloadRecord, start StartRecord,
	workerID string, control int64, now time.Time,
) (workloads.WorkloadRecord, StartRecord) {
	workload.LastReservation++
	start.State, start.WorkerID = workloads.StartReserved, workerID
	start.Reservation, start.ReservedAt = workload.LastReservation, now
	start.ReservationControl = control
	start.RetryAfter, start.ProgressedAt = time.Time{}, time.Time{}
	start.ListedReservation, start.Progress = 0, nil

	return workload, start
}
