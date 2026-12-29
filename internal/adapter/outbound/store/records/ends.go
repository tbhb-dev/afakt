// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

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
	startKey, startErr := s.databaseID("workload_start", claim.StartID)
	workerKey, workerErr := s.databaseID("worker", claim.WorkerID)

	err := errors.Join(startErr, workerErr)
	if err != nil {
		return err
	}

	return s.transaction(ctx, func(transaction *sql.Tx) error {
		err := s.lockRun(ctx, transaction, workerKey, claim.Run)
		if err != nil {
			return err
		}

		parent, err := startWorkload(ctx, transaction, startKey)
		if err == nil {
			err = s.lockWorkload(ctx, transaction, parent)
		}

		if err != nil {
			return err
		}

		start, holder, reservation, err := s.lockStart(ctx, transaction, startKey)
		if err != nil {
			return err
		}

		if holder != workerKey || reservation != claim.Reservation ||
			start.state != workload.StartClaimed && start.state != workload.StartEnded {
			return worker.ErrClaimRefused
		}

		return work(transaction, start)
	})
}

// lockRun holds the row of a worker that isn't removed and whose current run is
// this one.
func (s Store) lockRun(ctx context.Context, transaction *sql.Tx, key string, run uint64) error {
	last, err := s.lockWorker(ctx, transaction, key)
	if errors.Is(err, sql.ErrNoRows) ||
		err == nil && (last.removed || uint64(max(last.run, 0)) != run) {
		return worker.ErrClaimRefused
	}

	return err
}

// startWorkload returns the workload of a start, which never changes.
func startWorkload(ctx context.Context, transaction *sql.Tx, start string) (string, error) {
	var parent string

	err := transaction.QueryRowContext(ctx,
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
		FROM workload_starts WHERE id=$1`+s.forUpdate(), key).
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

// writeResult stores the outcome of a locked start that has none, and each of
// its times unless the start already has one.
func (s Store) writeResult(
	ctx context.Context, transaction *sql.Tx, start string, result worker.Result,
) error {
	outcome, exitCode := result.Verdict()

	_, err := transaction.ExecContext(ctx, `UPDATE workload_starts SET outcome=$2, reason=$3,
		exit_code=$4, started_at=coalesce(started_at, $5), finished_at=coalesce(finished_at, $6),
		revision=revision+1 WHERE id=$1`,
		start, outcome, optional(result.Reason), exitCode,
		s.timeValue(result.StartedAt), s.timeValue(result.FinishedAt))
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
