// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// RefuseInstance returns a reserved instance that its worker doesn't take, or that got
// no further there. With a reason that no worker can get past, the instance ends as
// failed. With every other, the reservation is withdrawn, and the next try
// waits, longer after each failure. Both give the room back. The instance keeps the
// reason with the worker's name, which stays after the worker is gone.
func RefuseInstance(
	instance InstanceRecord, worker, reason, message string, now time.Time,
) InstanceRecord {
	after := instance

	if Permanent(reason) {
		after, _ = End(instance, FailUnclaimed(reason), now)
	} else {
		after.Refusals++
		after.RetryAfter = now.Add(RetryDelay(after.Refusals))
		after = Withdraw(after)
	}

	after.RefusedBy, after.RefusalReason, after.RefusalMessage = worker, reason, CleanText(message)

	return after
}

// Explain returns an instance that ended on its worker with the worker's words
// for why, such as where the log of a failed boot is. Words for another reason
// than the one that the instance ended with change nothing.
func Explain(instance InstanceRecord, worker string, result workloads.Result) InstanceRecord {
	after := instance
	if result.Message != "" && result.Reason != "" && instance.Reason == result.Reason {
		after.RefusedBy, after.RefusalReason = worker, result.Reason
		after.RefusalMessage = CleanText(result.Message)
	}

	return after
}

// Withdraw takes a reservation back and frees its room. The instance keeps its age.
func Withdraw(instance InstanceRecord) InstanceRecord {
	if instance.State == workloads.InstanceReserved {
		instance.State = workloads.InstanceWithdrawn
	}

	return instance
}

// ReservationOf is what the server knows of a reservation that no worker has
// claimed. A listing of another reservation says nothing about this one.
func ReservationOf(instance InstanceRecord, worker WorkerRow) workloads.Reservation {
	reservation := workloads.Reservation{
		ReservedAt: instance.ReservedAt, ReportedAt: worker.ReportedAt, ProgressedAt: time.Time{},
	}
	if instance.ListedReservation == instance.Reservation {
		reservation.ProgressedAt = instance.ProgressedAt
	}

	return reservation
}
