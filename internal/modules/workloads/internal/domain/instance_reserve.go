// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Reservable checks a candidate again under the workload and instance locks.
func Reservable(
	workload workloads.WorkloadRecord, instance InstanceRecord, workerID string, now time.Time,
) bool {
	ready := instance.State == workloads.InstanceWaiting ||
		instance.State == workloads.InstanceWithdrawn && !instance.RetryAfter.After(now)

	return ready && instance.StopRequestedAt.IsZero() && Claimable(workload) &&
		(workload.WorkerID == "" || workload.WorkerID == workerID)
}

// Reserve binds the instance to the worker with a new reservation and control
// number. A retry keeps its original place in the queue and refusal history.
func Reserve(
	workload workloads.WorkloadRecord, instance InstanceRecord,
	workerID string, control int64, now time.Time,
) (workloads.WorkloadRecord, InstanceRecord) {
	workload.LastReservation++
	instance.State, instance.WorkerID = workloads.InstanceReserved, workerID
	instance.Reservation, instance.ReservedAt = workload.LastReservation, now
	instance.ReservationControl = control
	instance.RetryAfter, instance.ProgressedAt = time.Time{}, time.Time{}
	instance.ListedReservation, instance.Progress = 0, nil

	return workload, instance
}
