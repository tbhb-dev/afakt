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

// instanceStatusColumns are what became of an instance, in the order of targets.
const instanceStatusColumns = `s.worker_id, s.reservation_no, s.reserved_at, s.claimed_at,
	s.started_at, s.finished_at, s.ended_at, s.stop_requested_at, s.stop_reason, s.outcome,
	s.reason, s.exit_code, s.refusals, s.retry_after, s.refusal_reason, s.refusal_message,
	s.refusal_worker_name,
	(SELECT reported_at FROM workers WHERE workers.id=s.worker_id),
	s.claim_run, s.claim_control_no, s.deadline_at, s.stop_control_no, s.termination_grace,
	s.had_creation_marker, s.listed_no, s.progress, s.progressed_at, s.reserve_control_no,
	s.patch_failure`

// instanceStatus reads the columns that can be NULL until something happens to an instance.
type instanceStatus struct {
	worker, stopReason, outcome, reason sql.NullString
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
	patchFailure                        sql.NullString
}

func (s *instanceStatus) targets() []any {
	return []any{
		&s.worker, &s.reservation, &s.reserved, &s.claimed, &s.started,
		&s.finished, &s.ended, &s.stopRequested, &s.stopReason, &s.outcome, &s.reason, &s.exitCode,
		&s.refusals, &s.retryAfter, &s.refusal, &s.message, &s.refusedBy, &s.reported,
		&s.claimRun, &s.claimControl, &s.deadline, &s.stopControl, &s.grace,
		&s.marker, &s.listed, &s.progress, &s.progressed, &s.reserveControl,
		&s.patchFailure,
	}
}

// apply puts the values into the domain's record, apart from the worker's ID.
func (s *instanceStatus) apply(instance *domain.InstanceRecord) {
	instance.Reservation, instance.ReservationControl = s.reservation.Int64, s.reserveControl.Int64
	instance.ReservedAt, instance.ClaimedAt = s.reserved.Time, s.claimed.Time
	instance.StartedAt, instance.FinishedAt, instance.EndedAt = s.started.Time, s.finished.Time, s.ended.Time
	instance.StopRequestedAt, instance.StopReason = s.stopRequested.Time, s.stopReason.String
	instance.Outcome, instance.Reason = workloads.Outcome(s.outcome.String), s.reason.String

	instance.Refusals, instance.RetryAfter = s.refusals, s.retryAfter.Time
	instance.RefusalReason, instance.RefusalMessage = s.refusal.String, s.message.String
	instance.RefusedBy = s.refusedBy.String
	instance.Patch.Failure = workloads.PatchFailure(s.patchFailure.String)
	instance.WorkerReportedAt = s.reported.Time

	instance.ClaimRun, instance.ClaimControl = s.claimRun.Int64, s.claimControl.Int64
	instance.Deadline, instance.StopControl = s.deadline.Time, s.stopControl.Int64
	instance.ListedReservation, instance.ProgressedAt = s.listed.Int64, s.progressed.Time

	if s.exitCode.Valid {
		instance.ExitCode = &s.exitCode.V
	}

	if s.grace.Valid {
		grace := time.Duration(s.grace.Int64)
		instance.Grace = &grace
	}

	if s.marker.Valid {
		instance.CreationMarker = &s.marker.Bool
	}

	if s.progress.Valid {
		instance.Progress = &s.progress.Int64
	}
}
