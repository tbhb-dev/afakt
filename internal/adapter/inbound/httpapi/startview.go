// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi

import (
	"fmt"
	"math"
	"strings"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// startView is a start as the API shows it, without its command. A value that the
// start doesn't have is left out.
func startView(start workload.Start) serverv1.WorkloadStart {
	var view serverv1.WorkloadStart

	view.Id, view.WorkloadID = start.ID, start.WorkloadID
	view.CreatedAt = start.CreatedAt.UTC().Format(time.RFC3339Nano)
	view.Exclusive, view.ExclusiveText = start.Exclusive, start.ExclusiveText
	view.State = serverv1.WorkloadStartState(serverv1.Value(start.State))
	view.Stdout = serverv1.WorkloadStartStdout(serverv1.Value(start.Stdout.State()))
	view.Stderr = serverv1.WorkloadStartStderr(serverv1.Value(start.Stderr.State()))
	view.OutputMissing = start.OutputMissing
	view.WorkerID, view.ExitCode = optional(start.WorkerID), start.ExitCode
	view.StopReason = optional(serverv1.Value(start.StopReason))
	view.Reason = optional(serverv1.Value(start.Reason))
	view.ReservedAt, view.ClaimedAt = timestamp(start.ReservedAt), timestamp(start.ClaimedAt)
	view.StartedAt, view.FinishedAt = timestamp(start.StartedAt), timestamp(start.FinishedAt)
	view.EndedAt, view.StopRequestedAt = timestamp(start.EndedAt), timestamp(start.StopRequestedAt)

	if number := start.Reservation; number > 0 && number <= math.MaxInt {
		view.Reservation = new(int(number))
	}

	if start.Outcome != "" {
		view.Outcome = new(serverv1.WorkloadStartOutcome(serverv1.Value(start.Outcome)))
	}

	if start.ActiveDeadline > 0 {
		view.ActiveDeadline = new(shortDuration(start.ActiveDeadline))
	}

	showRefusal(&view, start)

	// Worked out at each read, and never stored.
	silent := !start.WorkerReportedAt.IsZero() &&
		time.Since(start.WorkerReportedAt) > worker.UnreachableAfter
	if start.State == workload.StartClaimed && silent {
		view.Unreachable = new(true)
	}

	return view
}

// showRefusal adds why a worker didn't take the start, and when the next try is
// due. A start whose reservation the server took back shows as one that waits,
// without the reservation.
func showRefusal(view *serverv1.WorkloadStart, start workload.Start) {
	if start.State == workload.StartWithdrawn {
		view.State = serverv1.WorkloadStartStateWaiting
		view.WorkerID, view.Reservation, view.ReservedAt = nil, nil, nil
	}

	if view.State == serverv1.WorkloadStartStateWaiting {
		view.RetryAfter = timestamp(start.RetryAfter)
	}

	waited := view.State == serverv1.WorkloadStartStateWaiting || start.State == workload.StartEnded
	if waited && start.RefusalReason != "" {
		view.Refusal = &serverv1.WorkloadStartRefusal{
			WorkerName: start.RefusedBy, Reason: serverv1.Value(start.RefusalReason),
			Message: optional(start.RefusalMessage), Count: start.Refusals,
		}
	}
}

// optional leaves an empty text out of an answer.
func optional(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}

// timestamp writes a time as createdAt, and leaves out one that isn't set.
func timestamp(instant time.Time) *string {
	if instant.IsZero() {
		return nil
	}

	return new(instant.UTC().Format(time.RFC3339Nano))
}

// shortDuration writes a positive duration with whole numbers of h, m, s and ms,
// and without the units that are zero, as in 1h30m. It drops less than 1ms.
func shortDuration(duration time.Duration) string {
	var text strings.Builder

	rest := max(duration, time.Millisecond)

	for _, unit := range []struct {
		size time.Duration
		name string
	}{{time.Hour, "h"}, {time.Minute, "m"}, {time.Second, "s"}, {time.Millisecond, "ms"}} {
		if count := rest / unit.size; count > 0 {
			fmt.Fprintf(&text, "%d%s", count, unit.name)
		}

		rest %= unit.size
	}

	return text.String()
}
