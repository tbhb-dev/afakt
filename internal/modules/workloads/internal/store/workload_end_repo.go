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
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// SaveInstance writes a locked instance with its output streams, and raises its
// revision. What a caller asked for when the instance began never changes, and
// neither does how far a stream is stored. An instance that has ended can only be
// saved inside [Store.InTx], which then cuts its open requests.
func (s *Store) SaveInstance(ctx context.Context, instance domain.InstanceRecord) error {
	key, keyErr := s.db.ID("workload_instance", instance.ID)
	worker, workerErr := s.db.OptionalID("worker", instance.WorkerID)

	err := errors.Join(keyErr, workerErr)
	if err != nil {
		return err
	}

	var grace sql.NullInt64
	if instance.Grace != nil {
		grace = sql.NullInt64{Int64: int64(*instance.Grace), Valid: true}
	}

	// Every end is written here, so no caller has to remember its requests. The
	// note comes first: without a transaction that cuts, nothing is written.
	if instance.State == workloads.InstanceEnded {
		err = app.NoteEnd(ctx, instance.ID)
		if err != nil {
			return errors.Join(err)
		}
	}

	const update = `UPDATE workload_instances SET state=$2, worker_id=$3, reservation_no=$4,
		reserved_at=$5, claimed_at=$6, started_at=$7, finished_at=$8, ended_at=$9,
		stop_requested_at=$10, stop_reason=$11, outcome=$12, reason=$13, exit_code=$14,
		refusals=$15, retry_after=$16, refusal_reason=$17, refusal_message=$18,
		refusal_worker_name=$19, claim_run=$20, claim_control_no=$21, deadline_at=$22,
		stop_control_no=$23, termination_grace=$24, had_creation_marker=$25, listed_no=$26,
		progress=$27, progressed_at=$28, is_output_missing=$29, reserve_control_no=$30,
		patch_failure=CASE WHEN EXISTS (SELECT 1 FROM workload_patches p WHERE p.instance_id=$1)
			THEN NULL ELSE CAST($31 AS text) END,
		revision=revision+1,
		isolation_level=CASE WHEN claimed_at IS NULL
			THEN (SELECT k.isolation_level FROM workers k WHERE k.id=$3) ELSE isolation_level END
		WHERE id=$1`

	err = s.exec(ctx, update, key, instance.State, worker, positive(instance.Reservation),
		s.db.TimeValue(instance.ReservedAt), s.db.TimeValue(instance.ClaimedAt),
		s.db.TimeValue(instance.StartedAt), s.db.TimeValue(instance.FinishedAt),
		s.db.TimeValue(instance.EndedAt), s.db.TimeValue(instance.StopRequestedAt),
		database.Optional(instance.StopReason), database.Optional(string(instance.Outcome)),
		database.Optional(instance.Reason), instance.ExitCode, instance.Refusals,
		s.db.TimeValue(instance.RetryAfter), database.Optional(instance.RefusalReason),
		database.Optional(instance.RefusalMessage), database.Optional(instance.RefusedBy),
		positive(instance.ClaimRun), positive(instance.ClaimControl),
		s.db.TimeValue(instance.Deadline), positive(instance.StopControl), grace,
		instance.CreationMarker, positive(instance.ListedReservation), instance.Progress,
		s.db.TimeValue(instance.ProgressedAt), instance.OutputMissing,
		positive(instance.ReservationControl),
		database.Optional(string(instance.Patch.Failure)))
	if err != nil {
		return fmt.Errorf("save the instance: %w", err)
	}

	err = s.saveStream(ctx, key, workloads.Stdout, instance.Stdout)
	if err != nil {
		return err
	}

	return s.saveStream(ctx, key, workloads.Stderr, instance.Stderr)
}

// positive stores a number that counts from one, or NULL without one.
func positive(number int64) sql.NullInt64 {
	return sql.NullInt64{Int64: number, Valid: number > 0}
}

// saveStream writes what became of one stream of a locked instance. A stream that
// nothing is known of needs no row, and a sealed one keeps its time.
func (s *Store) saveStream(
	ctx context.Context, instance string, stream workloads.Stream, output workloads.Output,
) error {
	var none workloads.Output
	if output == none {
		return nil
	}

	var sealed time.Time
	if output.Sealed {
		sealed = time.Now()
	}

	err := s.exec(
		ctx,
		`INSERT INTO workload_outputs
		(instance_id, stream, complete_size, expected_size, is_missing, sealed_at)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (instance_id, stream) DO UPDATE SET
		expected_size=excluded.expected_size, is_missing=excluded.is_missing,
		sealed_at=coalesce(workload_outputs.sealed_at, excluded.sealed_at)`,
		instance,
		string(stream),
		output.Size,
		output.Expected,
		output.Missing,
		s.db.TimeValue(sealed),
	)
	if err != nil {
		return fmt.Errorf("save the output stream: %w", err)
	}

	return nil
}
