// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// claimedStart is a start that's locked for the worker that claimed it.
type claimedStart struct {
	key        string
	state      workload.StartState
	hasOutcome bool
}

// claimant runs work with the locks of the worker, the workload and the start
// held, once it has checked under them that the claim's worker, with its current
// run, holds the start with this reservation. An ended start passes too, so that
// a repeated message gets its answer.
func (s Store) claimant(
	ctx context.Context, claim worker.Claim,
	work func(transaction *sql.Tx, start claimedStart) error,
) error {
	startKey, startErr := s.database.ID("workload_start", claim.StartID)
	workerKey, workerErr := s.database.ID("worker", claim.WorkerID)

	err := errors.Join(startErr, workerErr)
	if err != nil {
		return err
	}

	return s.database.Transaction(ctx, func(transaction *sql.Tx) error {
		found, err := s.lockHeld(ctx, transaction, workerKey, startKey, claim)
		if err != nil {
			return err
		}

		// A removed worker only learns what stands.
		open := found.start.state == workload.StartClaimed && !found.removed
		if !found.holds || !open && found.start.state != workload.StartEnded {
			return worker.ErrClaimRefused
		}

		return work(transaction, found.start)
	})
}

// lockedStart is a start that a worker says something about, under the locks.
type lockedStart struct {
	start claimedStart
	// holds says that the start names the worker with the message's
	// reservation, and removed that somebody has removed the worker.
	holds, removed bool
}

// lockHeld locks the worker with the message's run, then the workload of the
// start, then the start.
func (s Store) lockHeld(
	ctx context.Context, transaction *sql.Tx, workerKey, startKey string, claim worker.Claim,
) (lockedStart, error) {
	var found lockedStart

	removed, err := s.lockRun(ctx, transaction, workerKey, claim.Run)
	if err != nil {
		return found, err
	}

	parent, err := startWorkload(ctx, transaction, startKey)
	if err == nil {
		err = s.lockWorkload(ctx, transaction, parent)
	}

	if err != nil {
		return found, err
	}

	start, holder, reservation, err := s.lockStart(ctx, transaction, startKey)
	found.start, found.removed = start, removed
	found.holds = holder == workerKey && reservation == claim.Reservation

	return found, err
}

// lockRun holds the row of a worker whose last run is this one, and says whether
// somebody removed the worker.
func (s Store) lockRun(
	ctx context.Context, transaction *sql.Tx, key string, run uint64,
) (bool, error) {
	last, err := s.lockWorker(ctx, transaction, key)
	if errors.Is(err, sql.ErrNoRows) || err == nil && uint64(max(last.run, 0)) != run {
		return false, worker.ErrClaimRefused
	}

	return last.removed, err
}

// startWorkload returns the workload of a start, which never changes.
func startWorkload(ctx context.Context, from querier, start string) (string, error) {
	var parent string

	err := from.QueryRowContext(ctx,
		"SELECT workload_id FROM workload_starts WHERE id=$1", start).Scan(&parent)
	if errors.Is(err, sql.ErrNoRows) {
		return "", workload.ErrNotFound
	}

	if err != nil {
		return "", fmt.Errorf("read workload start: %w", err)
	}

	return parent, nil
}

// lockStart holds a start's row, and returns its worker and reservation, which
// are empty without them.
func (s Store) lockStart(
	ctx context.Context, transaction *sql.Tx, key string,
) (claimedStart, string, uint64, error) {
	var (
		start           = claimedStart{key: key, state: "", hasOutcome: false}
		holder, outcome sql.NullString
		reservation     sql.NullInt64
	)

	err := transaction.QueryRowContext(ctx, `SELECT state, worker_id, reservation_no, outcome
		FROM workload_starts WHERE id=$1`+s.database.ForUpdate(), key).
		Scan(&start.state, &holder, &reservation, &outcome)
	if err != nil {
		return start, "", 0, fmt.Errorf("lock workload start: %w", err)
	}

	start.hasOutcome = outcome.Valid

	// The database allows only positive reservation numbers.
	return start, holder.String, uint64(max(reservation.Int64, 0)), nil
}

// RecordOutcome stores how a main process ended. The start stays claimed and
// keeps its room, because its virtual machine may still exist. The first
// outcome stays.
func (s Store) RecordOutcome(ctx context.Context, report worker.OutcomeReport) error {
	return s.claimant(ctx, report.Claim, func(transaction *sql.Tx, start claimedStart) error {
		if start.state == workload.StartEnded || start.hasOutcome {
			return nil
		}

		err := s.writeResult(ctx, transaction, start.key, report.Result)
		if err != nil {
			return err
		}

		return expectOutput(ctx, transaction, start.key, report.Result)
	})
}

// ConfirmEnd ends a claimed start in one transaction. It stores the outcome if
// there's none yet, closes both output streams and ends the start, which gives
// its room back. A repeated end changes nothing.
func (s Store) ConfirmEnd(ctx context.Context, report worker.EndReport) error {
	return s.claimant(ctx, report.Claim, func(transaction *sql.Tx, start claimedStart) error {
		if start.state == workload.StartEnded {
			return nil
		}

		if !start.hasOutcome {
			err := s.writeResult(ctx, transaction, start.key, report.Result)
			if err != nil {
				return err
			}
		}

		err := s.closeStreams(ctx, transaction, start.key, report.Result)
		if err != nil {
			return err
		}

		_, err = transaction.ExecContext(
			ctx,
			`UPDATE workload_starts SET state='ended',
			ended_at=$2, had_creation_marker=$3, started_at=coalesce(started_at, $4),
			finished_at=coalesce(finished_at, $5), revision=revision+1 WHERE id=$1`,
			start.key,
			s.database.TimeValue(time.Now()),
			report.CreationMarker,
			s.database.TimeValue(
				report.Result.StartedAt,
			),
			s.database.TimeValue(report.Result.FinishedAt),
		)
		if err != nil {
			return fmt.Errorf("end the start: %w", err)
		}

		return nil
	})
}

// closeStreams seals both output streams of a start that ends. It works out for
// each whether something is missing, and doesn't take the worker's word that
// nothing is.
func (s Store) closeStreams(
	ctx context.Context, transaction *sql.Tx, start string, result worker.Result,
) error {
	for stream, reported := range streams(result) {
		var (
			complete int64
			expected sql.NullInt64
			missing  bool
		)

		err := transaction.QueryRowContext(ctx, `SELECT complete_size, expected_size, is_missing
			FROM workload_outputs WHERE start_id=$1 AND stream=$2`, start, string(stream)).
			Scan(&complete, &expected, &missing)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("read output stream: %w", err)
		}

		// An earlier outcome can count more bytes than the end does.
		size := max(expected.Int64, reported.Size)
		gone := worker.MissingOutput(missing, reported.Missing, complete, size)

		err = s.sealStream(ctx, transaction, start, stream, size, gone)
		if err != nil {
			return err
		}
	}

	return nil
}

// sealStream takes no more of a stream, and records its expected size.
func (s Store) sealStream(
	ctx context.Context, transaction *sql.Tx, start string, stream workload.Stream,
	expected any, missing bool,
) error {
	_, err := transaction.ExecContext(ctx, `INSERT INTO workload_outputs
		(start_id, stream, complete_size, expected_size, is_missing, sealed_at)
		VALUES ($1, $2, 0, $3, $4, $5) ON CONFLICT (start_id, stream) DO UPDATE SET
		expected_size=excluded.expected_size, is_missing=excluded.is_missing,
		sealed_at=excluded.sealed_at`,
		start, string(stream), expected, missing, s.database.TimeValue(time.Now()))
	if err != nil {
		return fmt.Errorf("seal output stream: %w", err)
	}

	if missing {
		return markMissing(ctx, transaction, start, stream)
	}

	return nil
}

// writeResult stores the outcome of a locked start that has none, and each of
// its times unless the start already has one.
func (s Store) writeResult(
	ctx context.Context, transaction *sql.Tx, start string, result worker.Result,
) error {
	outcome, exitCode := result.Verdict()

	_, err := transaction.ExecContext(ctx, `UPDATE workload_starts SET outcome=$2, reason=$3,
		exit_code=$4, started_at=coalesce(started_at, $5), finished_at=coalesce(finished_at, $6),
		revision=revision+1 WHERE id=$1`,
		start, outcome, dialect.Optional(result.Reason), exitCode,
		s.database.TimeValue(result.StartedAt), s.database.TimeValue(result.FinishedAt))
	if err != nil {
		return fmt.Errorf("record the outcome: %w", err)
	}

	return nil
}

// expectOutput records the size that each stream should have, and what the
// worker says is missing.
func expectOutput(
	ctx context.Context, transaction *sql.Tx, start string, result worker.Result,
) error {
	for stream, expected := range streams(result) {
		_, err := transaction.ExecContext(ctx, `INSERT INTO workload_outputs
			(start_id, stream, complete_size, expected_size, is_missing) VALUES ($1, $2, 0, $3, $4)
			ON CONFLICT (start_id, stream) DO UPDATE SET expected_size=excluded.expected_size,
			is_missing=(workload_outputs.is_missing OR excluded.is_missing)`,
			start, string(stream), expected.Size, expected.Missing)
		if err != nil {
			return fmt.Errorf("record the expected output: %w", err)
		}

		if expected.Missing {
			err = markMissing(ctx, transaction, start, stream)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func streams(result worker.Result) map[workload.Stream]worker.ResultStream {
	return map[workload.Stream]worker.ResultStream{
		workload.Stdout: result.Stdout, workload.Stderr: result.Stderr,
	}
}
