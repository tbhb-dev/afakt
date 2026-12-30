// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"database/sql"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// startStatusColumns are what became of a start, in the order of targets.
const startStatusColumns = `worker_id, reservation_no, reserved_at, claimed_at, started_at,
	finished_at, ended_at, stop_requested_at, stop_reason, outcome, reason, exit_code,
	refusals, retry_after, refusal_reason, refusal_message, refusal_worker_name,
	(SELECT reported_at FROM workers WHERE workers.id=workload_starts.worker_id)`

// startStatus reads the columns that can be NULL until something happens to a start.
type startStatus struct {
	worker, stopReason, outcome, reason sql.NullString
	reservation                         sql.NullInt64
	exitCode                            sql.Null[int]
	reserved, claimed, started          dialect.Time
	finished, ended, stopRequested      dialect.Time
	refusals                            int
	retryAfter, reported                dialect.Time
	refusal, message, refusedBy         sql.NullString
}

func (s *startStatus) targets() []any {
	return []any{
		&s.worker, &s.reservation, &s.reserved, &s.claimed, &s.started,
		&s.finished, &s.ended, &s.stopRequested, &s.stopReason, &s.outcome, &s.reason, &s.exitCode,
		&s.refusals, &s.retryAfter, &s.refusal, &s.message, &s.refusedBy, &s.reported,
	}
}

// apply puts the values into the domain's record. publicID turns the worker's key
// into its ID.
func (s *startStatus) apply(
	start *workload.Start, publicID func(prefix, identifier string) (string, error),
) error {
	// The database allows only positive reservation numbers.
	start.Reservation = uint64(max(s.reservation.Int64, 0))
	start.ReservedAt, start.ClaimedAt = s.reserved.Time, s.claimed.Time
	start.StartedAt, start.FinishedAt, start.EndedAt = s.started.Time, s.finished.Time, s.ended.Time
	start.StopRequestedAt, start.StopReason = s.stopRequested.Time, s.stopReason.String
	start.Outcome, start.Reason = workload.Outcome(s.outcome.String), s.reason.String

	start.Refusals, start.RetryAfter = s.refusals, s.retryAfter.Time
	start.RefusalReason, start.RefusalMessage = s.refusal.String, s.message.String
	start.RefusedBy = s.refusedBy.String
	start.WorkerReportedAt = s.reported.Time

	if s.exitCode.Valid {
		start.ExitCode = &s.exitCode.V
	}

	if !s.worker.Valid {
		return nil
	}

	var err error

	start.WorkerID, err = publicID("worker", s.worker.String)

	return err
}
