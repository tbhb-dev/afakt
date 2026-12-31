// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Lock order: the worker, then the workload, then the start, then what depends
// on the start. Every change of a start that has a worker takes its locks in
// this order.

// openStart is a reserved or claimed start of a worker.
type openStart struct {
	key, parent          string
	state                workload.StartState
	reservation, claimed sql.NullInt64
}

// applyReport writes what a new report says about the worker's starts. The
// caller holds the worker's row, so no start of it changes its state meanwhile.
// It locks their workloads in the order of their IDs, whatever the order of the
// report's entries.
func (s Store) applyReport(
	ctx context.Context, transaction *sql.Tx, workerKey string, report worker.Report,
) error {
	entries := make(map[string][]worker.StartReport, len(report.Starts))

	for _, entry := range report.Starts {
		key, err := s.database.ID("workload_start", entry.ID)
		if err != nil {
			return err
		}

		entries[key] = append(entries[key], entry)
	}

	starts, err := openStarts(ctx, transaction, workerKey)
	if err != nil {
		return err
	}

	for _, start := range starts {
		err = s.applyStart(ctx, transaction, workerKey, report, start, entries[start.key])
		if err != nil {
			return err
		}
	}

	return nil
}

// openStarts returns the reserved and claimed starts of a worker, in the order
// of their workloads.
func openStarts(ctx context.Context, from querier, workerKey string) ([]openStart, error) {
	rows, err := from.QueryContext(ctx, `SELECT id, workload_id, state, reservation_no,
		claim_control_no FROM workload_starts WHERE worker_id=$1
		AND state IN ('reserved','claimed') ORDER BY workload_id`, workerKey)
	if err != nil {
		return nil, fmt.Errorf("list the worker's starts: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var starts []openStart

	for rows.Next() {
		var start openStart

		err = rows.Scan(&start.key, &start.parent, &start.state, &start.reservation,
			&start.claimed)
		if err != nil {
			return nil, fmt.Errorf("read a start of the worker: %w", err)
		}

		starts = append(starts, start)
	}

	return starts, errors.Join(rows.Err())
}

// applyStart writes what the report's entries say about one start. A claimed
// start that a complete report leaves out is lost.
func (s Store) applyStart(
	ctx context.Context, transaction *sql.Tx, workerKey string, report worker.Report,
	start openStart, entries []worker.StartReport,
) error {
	lost := len(entries) == 0 && start.coveredBy(report)
	if len(entries) == 0 && !lost {
		return nil
	}

	err := s.lockWorkload(ctx, transaction, start.parent)
	if err != nil {
		return err
	}

	if lost {
		return s.lose(ctx, transaction, absentStart{key: start.key, parent: start.parent}, "")
	}

	for _, entry := range entries {
		err = s.applyEntry(ctx, transaction, workerKey, start, entry)
		if err != nil {
			return err
		}
	}

	return nil
}

// coveredBy says whether a report that leaves the start out says that it's gone:
// the list is complete, and the control number that it repeats covers the claim.
// A report from before the claim says nothing about it.
func (o openStart) coveredBy(report worker.Report) bool {
	return o.state == workload.StartClaimed && report.Complete && report.Control != nil &&
		o.claimed.Valid && o.claimed.Int64 <= *report.Control
}

func (s Store) applyEntry(
	ctx context.Context, transaction *sql.Tx, workerKey string, start openStart,
	entry worker.StartReport,
) error {
	// An entry with another reservation says nothing about this one.
	if entry.Reservation != uint64(max(start.reservation.Int64, 0)) {
		return nil
	}

	if start.state == workload.StartReserved {
		return s.markProgress(ctx, transaction, start.key, entry)
	}

	return s.markStarted(ctx, transaction, workerKey, start.key, entry)
}

// markProgress records that the worker lists a reserved start, and the time if
// its preparation got further: a number that doesn't grow doesn't count. The
// casts keep PostgreSQL from taking the number, which can be a count of bytes,
// for a 32-bit one.
func (s Store) markProgress(
	ctx context.Context, transaction *sql.Tx, start string, entry worker.StartReport,
) error {
	progress := int64(-1)
	if entry.Progress != nil {
		progress = *entry.Progress
	}

	_, err := transaction.ExecContext(ctx, `UPDATE workload_starts SET
		listed_no=reservation_no, progress=NULLIF(CAST($2 AS bigint), -1), progressed_at=$3
		WHERE id=$1 AND (listed_no IS NULL OR listed_no<>reservation_no
		OR CAST($2 AS bigint)>coalesce(progress, -1))`,
		start, progress, s.database.TimeValue(time.Now()))
	if err != nil {
		return fmt.Errorf("record the progress of a preparation: %w", err)
	}

	return nil
}

// markStarted keeps the first time that the worker gives for the start of a main
// process of a claimed start.
func (s Store) markStarted(
	ctx context.Context, transaction *sql.Tx, workerKey, start string, entry worker.StartReport,
) error {
	if entry.StartedAt.IsZero() {
		return nil
	}

	_, err := transaction.ExecContext(ctx, `UPDATE workload_starts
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
