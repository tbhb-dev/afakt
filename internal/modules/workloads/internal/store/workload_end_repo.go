// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// SaveStart writes a locked start with its output streams, and raises its
// revision. What a caller asked for when the start began never changes, and
// neither does how far a stream is stored.
func (s *Store) SaveStart(ctx context.Context, start domain.StartRecord) error {
	key, keyErr := s.db.ID("workload_start", start.ID)
	worker, workerErr := s.db.OptionalID("worker", start.WorkerID)

	err := errors.Join(keyErr, workerErr)
	if err != nil {
		return err
	}

	var grace sql.NullInt64
	if start.Grace != nil {
		grace = sql.NullInt64{Int64: int64(*start.Grace), Valid: true}
	}

	const update = `UPDATE workload_starts SET state=$2, worker_id=$3, reservation_no=$4,
		reserved_at=$5, claimed_at=$6, started_at=$7, finished_at=$8, ended_at=$9,
		stop_requested_at=$10, stop_reason=$11, outcome=$12, reason=$13, exit_code=$14,
		refusals=$15, retry_after=$16, refusal_reason=$17, refusal_message=$18,
		refusal_worker_name=$19, claim_run=$20, claim_control_no=$21, deadline_at=$22,
		stop_control_no=$23, termination_grace=$24, had_creation_marker=$25, listed_no=$26,
		progress=$27, progressed_at=$28, is_output_missing=$29, reserve_control_no=$30,
		stop_signal=$31, revision=revision+1
		WHERE id=$1`

	err = s.exec(ctx, update, key, start.State, worker, positive(start.Reservation),
		s.db.TimeValue(start.ReservedAt), s.db.TimeValue(start.ClaimedAt),
		s.db.TimeValue(start.StartedAt), s.db.TimeValue(start.FinishedAt),
		s.db.TimeValue(start.EndedAt), s.db.TimeValue(start.StopRequestedAt),
		database.Optional(start.StopReason), database.Optional(string(start.Outcome)),
		database.Optional(start.Reason), start.ExitCode, start.Refusals,
		s.db.TimeValue(start.RetryAfter), database.Optional(start.RefusalReason),
		database.Optional(start.RefusalMessage), database.Optional(start.RefusedBy),
		positive(start.ClaimRun), positive(start.ClaimControl), s.db.TimeValue(start.Deadline),
		positive(start.StopControl), grace, start.CreationMarker,
		positive(start.ListedReservation), start.Progress, s.db.TimeValue(start.ProgressedAt),
		start.OutputMissing, positive(start.ReservationControl),
		database.Optional(string(start.StopSignal)))
	if err != nil {
		return fmt.Errorf("save the start: %w", err)
	}

	err = s.saveStream(ctx, key, workloads.Stdout, start.Stdout)
	if err != nil {
		return err
	}

	return s.saveStream(ctx, key, workloads.Stderr, start.Stderr)
}

// positive stores a number that counts from one, or NULL without one.
func positive(number int64) sql.NullInt64 {
	return sql.NullInt64{Int64: number, Valid: number > 0}
}

// saveStream writes what became of one stream of a locked start. A stream that
// nothing is known of needs no row, and a sealed one keeps its time.
func (s *Store) saveStream(
	ctx context.Context, start string, stream workloads.Stream, output workloads.Output,
) error {
	var none workloads.Output
	if output == none {
		return nil
	}

	var sealed time.Time
	if output.Sealed {
		sealed = time.Now()
	}

	err := s.exec(ctx, `INSERT INTO workload_outputs
		(start_id, stream, complete_size, expected_size, is_missing, sealed_at)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (start_id, stream) DO UPDATE SET
		expected_size=excluded.expected_size, is_missing=excluded.is_missing,
		sealed_at=coalesce(workload_outputs.sealed_at, excluded.sealed_at)`,
		start, string(stream), output.Size, output.Expected, output.Missing, s.db.TimeValue(sealed))
	if err != nil {
		return fmt.Errorf("save the output stream: %w", err)
	}

	return nil
}
