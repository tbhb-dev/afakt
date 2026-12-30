// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Lock order: the worker, then the workload, then the start, then what depends
// on the start. Every change of a start that has a worker takes its locks in
// this order.

// applyReport writes what a new report says about the worker's starts. The
// caller holds the worker's row.
func (s Store) applyReport(
	ctx context.Context, transaction *sql.Tx, workerKey string, report worker.Report,
) error {
	for _, entry := range report.Starts {
		err := s.markStarted(ctx, transaction, workerKey, entry)
		if err != nil {
			return err
		}
	}

	return s.loseAbsent(ctx, transaction, workerKey, report)
}

// markStarted keeps the first time that the worker gives for the start of a main
// process. An entry that doesn't match a claimed start of this worker changes
// nothing.
func (s Store) markStarted(
	ctx context.Context, transaction *sql.Tx, workerKey string, entry worker.StartReport,
) error {
	if entry.StartedAt.IsZero() {
		return nil
	}

	start, err := s.database.ID("workload_start", entry.ID)
	if err != nil {
		return err
	}

	const claimed = ` FROM workload_starts WHERE id=$1 AND worker_id=$2 AND reservation_no=$3
		AND state='claimed' AND started_at IS NULL`

	var parent string

	err = transaction.QueryRowContext(ctx, "SELECT workload_id"+claimed,
		start, workerKey, entry.Reservation).Scan(&parent)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read reported start: %w", err)
	}

	err = s.lockWorkload(ctx, transaction, parent)
	if err != nil {
		return err
	}

	_, err = transaction.ExecContext(ctx, `UPDATE workload_starts
		SET started_at=$4, revision=revision+1 WHERE id=$1 AND worker_id=$2
		AND reservation_no=$3 AND state='claimed' AND started_at IS NULL`,
		start, workerKey, entry.Reservation, s.database.TimeValue(entry.StartedAt))
	if err != nil {
		return fmt.Errorf("record the start of a main process: %w", err)
	}

	return nil
}

// lockWorkload holds a workload's row. It doesn't keep anyone from referring to
// the workload.
func (s Store) lockWorkload(ctx context.Context, transaction *sql.Tx, key string) error {
	query := "SELECT id FROM workloads WHERE id=$1"
	if s.database.Postgres {
		query += " FOR NO KEY UPDATE"
	}

	err := transaction.QueryRowContext(ctx, query, key).Scan(new(string))
	if err != nil {
		return fmt.Errorf("lock workload: %w", err)
	}

	return nil
}
