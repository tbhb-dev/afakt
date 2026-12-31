// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"database/sql"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// startStatusColumns are what became of a start, in the order of targets.
const startStatusColumns = `s.worker_id, s.reservation_no, s.reserved_at, s.claimed_at,
	s.started_at, s.finished_at, s.ended_at, s.stop_requested_at, s.stop_reason, s.outcome,
	s.reason, s.exit_code, s.refusals, s.retry_after, s.refusal_reason, s.refusal_message,
	s.refusal_worker_name,
	(SELECT reported_at FROM workers WHERE workers.id=s.worker_id),
	s.claim_run, s.claim_control_no, s.deadline_at, s.stop_control_no, s.termination_grace,
	s.stop_signal,
	s.had_creation_marker, s.listed_no, s.progress, s.progressed_at, s.reserve_control_no`

// startStatus reads the columns that can be NULL until something happens to a start.
type startStatus struct {
	worker, stopReason, outcome, reason sql.NullString
	stopSignal                          sql.NullString
	reservation                         sql.NullInt64
	exitCode                            sql.Null[int]
	reserved, claimed, started          database.Time
	finished, ended, stopRequested      database.Time
	refusals                            int
	retryAfter, reported                database.Time
	refusal, message, refusedBy         sql.NullString
	claimRun, claimControl, stopControl sql.NullInt64
	deadline, progressed                database.Time
	grace, listed, progress             sql.NullInt64
	marker                              sql.NullBool
	reserveControl                      sql.NullInt64
}

func (s *startStatus) targets() []any {
	return []any{
		&s.worker, &s.reservation, &s.reserved, &s.claimed, &s.started,
		&s.finished, &s.ended, &s.stopRequested, &s.stopReason, &s.outcome, &s.reason, &s.exitCode,
		&s.refusals, &s.retryAfter, &s.refusal, &s.message, &s.refusedBy, &s.reported,
		&s.claimRun, &s.claimControl, &s.deadline, &s.stopControl, &s.grace, &s.stopSignal,
		&s.marker, &s.listed, &s.progress, &s.progressed, &s.reserveControl,
	}
}

// apply puts the values into the domain's record, apart from the worker's ID.
func (s *startStatus) apply(start *domain.StartRecord) {
	start.Reservation, start.ReservationControl = s.reservation.Int64, s.reserveControl.Int64
	start.ReservedAt, start.ClaimedAt = s.reserved.Time, s.claimed.Time
	start.StartedAt, start.FinishedAt, start.EndedAt = s.started.Time, s.finished.Time, s.ended.Time
	start.StopRequestedAt, start.StopReason = s.stopRequested.Time, s.stopReason.String
	start.Outcome, start.Reason = workloads.Outcome(s.outcome.String), s.reason.String

	start.Refusals, start.RetryAfter = s.refusals, s.retryAfter.Time
	start.RefusalReason, start.RefusalMessage = s.refusal.String, s.message.String
	start.RefusedBy = s.refusedBy.String
	start.WorkerReportedAt = s.reported.Time

	start.ClaimRun, start.ClaimControl = s.claimRun.Int64, s.claimControl.Int64
	start.Deadline, start.StopControl = s.deadline.Time, s.stopControl.Int64
	start.StopSignal = workloads.Signal(s.stopSignal.String)
	start.ListedReservation, start.ProgressedAt = s.listed.Int64, s.progressed.Time

	if s.exitCode.Valid {
		start.ExitCode = &s.exitCode.V
	}

	if s.grace.Valid {
		grace := time.Duration(s.grace.Int64)
		start.Grace = &grace
	}

	if s.marker.Valid {
		start.CreationMarker = &s.marker.Bool
	}

	if s.progress.Valid {
		start.Progress = &s.progress.Int64
	}
}
