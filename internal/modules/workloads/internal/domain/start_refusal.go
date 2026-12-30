// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// RefuseStart returns a reserved start that its worker doesn't take, or that got
// no further there. With a reason that no worker can get past, the start ends as
// failed. With every other, the reservation is withdrawn, and the next try
// waits, longer after each failure. Both give the room back. The start keeps the
// reason with the worker's name, which stays after the worker is gone.
func RefuseStart(
	start StartRecord, worker, reason, message string, now time.Time,
) StartRecord {
	after := start

	if Permanent(reason) {
		after, _ = End(start, FailUnclaimed(reason), now)
	} else {
		after.Refusals++
		after.RetryAfter = now.Add(RetryDelay(after.Refusals))
		after = Withdraw(after)
	}

	after.RefusedBy, after.RefusalReason, after.RefusalMessage = worker, reason, CleanText(message)

	return after
}

// Withdraw takes a reservation back and frees its room. The start keeps its age.
func Withdraw(start StartRecord) StartRecord {
	if start.State == workloads.StartReserved {
		start.State = workloads.StartWithdrawn
	}

	return start
}

// ReservationOf is what the server knows of a reservation that no worker has
// claimed. A listing of another reservation says nothing about this one.
func ReservationOf(start StartRecord, worker WorkerRow) workloads.Reservation {
	reservation := workloads.Reservation{
		ReservedAt: start.ReservedAt, ReportedAt: worker.ReportedAt, ProgressedAt: time.Time{},
	}
	if start.ListedReservation == start.Reservation {
		reservation.ProgressedAt = start.ProgressedAt
	}

	return reservation
}

// TakeBack says what becomes of a reservation at now, for a server that has
// watched since watching, and has had its work queue since answering, which is
// zero while the queue doesn't answer. Without the queue, the worker can't have
// got the start, so only an answering queue makes it unlisted.
func TakeBack(
	reservation workloads.Reservation, now, watching, answering time.Time,
) workloads.Verdict {
	verdict := reservation.Judge(now, watching)
	if verdict == workloads.Unlisted &&
		(answering.IsZero() || reservation.Judge(now, answering) != workloads.Unlisted) {
		return workloads.Keeps
	}

	return verdict
}
