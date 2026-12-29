// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// absentStart is a claimed start that a report leaves out.
type absentStart struct{ key, parent string }

// loseAbsent ends as lost each claimed start of the worker that a complete
// report leaves out, if the control number that the report repeats covers the
// claim. A report from before the claim says nothing about it. The caller holds
// the worker's row, and the report is the newest of its current run.
func (s Store) loseAbsent(
	ctx context.Context, transaction *sql.Tx, workerKey string, report worker.Report,
) error {
	if !report.Complete || report.Control == nil {
		return nil
	}

	absent, err := s.absentStarts(ctx, transaction, workerKey, *report.Control, report.Starts)
	if err != nil {
		return err
	}

	for _, start := range absent {
		err = s.lose(ctx, transaction, start, "")
		if err != nil {
			return err
		}
	}

	return nil
}

// absentStarts returns the claimed starts that control covers and that no entry
// names. An entry with another reservation still names its start.
func (s Store) absentStarts(
	ctx context.Context, transaction *sql.Tx, workerKey string, control int64,
	entries []worker.StartReport,
) ([]absentStart, error) {
	listed := make([]string, 0, len(entries))

	for _, entry := range entries {
		key, err := s.databaseID("workload_start", entry.ID)
		if err != nil {
			return nil, err
		}

		listed = append(listed, key)
	}

	rows, err := transaction.QueryContext(ctx, `SELECT id, workload_id FROM workload_starts
		WHERE worker_id=$1 AND state='claimed' AND claim_control_no<=$2 ORDER BY id`,
		workerKey, control)
	if err != nil {
		return nil, fmt.Errorf("list claimed starts: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var absent []absentStart

	for rows.Next() {
		var start absentStart

		err = rows.Scan(&start.key, &start.parent)
		if err != nil {
			return nil, fmt.Errorf("read a claimed start: %w", err)
		}

		if !slices.Contains(listed, start.key) {
			absent = append(absent, start)
		}
	}

	return absent, errors.Join(rows.Err())
}

// lose ends a start that its worker no longer has. An outcome that's already
// known stays, and nobody learns whether the command ran. What a stream still
// waited for is missing. No file is deleted.
// The reason, if there is one, counts only with a new outcome.
func (s Store) lose(
	ctx context.Context, transaction *sql.Tx, start absentStart, reason string,
) error {
	err := s.lockWorkload(ctx, transaction, start.parent)
	if err != nil {
		return err
	}

	locked, _, _, err := s.lockStart(ctx, transaction, start.key)
	if err != nil || locked.state != workload.StartClaimed {
		return err
	}

	for _, stream := range []workload.Stream{workload.Stdout, workload.Stderr} {
		err = s.breakStream(ctx, transaction, start.key, stream)
		if err != nil {
			return err
		}
	}

	_, err = transaction.ExecContext(ctx, `UPDATE workload_starts SET state='ended',
		outcome=coalesce(outcome, $2), reason=CASE WHEN outcome IS NULL THEN $4 ELSE reason END,
		ended_at=$3, revision=revision+1 WHERE id=$1`,
		start.key, worker.Lost, s.timeValue(time.Now()), optional(reason))
	if err != nil {
		return fmt.Errorf("end the lost start: %w", err)
	}

	return nil
}

// breakStream seals a stream that's still open, as one that misses something.
func (s Store) breakStream(
	ctx context.Context, transaction *sql.Tx, start string, stream workload.Stream,
) error {
	result, err := transaction.ExecContext(ctx, `INSERT INTO workload_outputs
		(start_id, stream, complete_size, is_missing, sealed_at) VALUES ($1, $2, 0, true, $3)
		ON CONFLICT (start_id, stream) DO UPDATE SET is_missing=true,
		sealed_at=excluded.sealed_at WHERE workload_outputs.sealed_at IS NULL`,
		start, string(stream), s.timeValue(time.Now()))
	if err != nil {
		return fmt.Errorf("close a lost stream: %w", err)
	}

	changed, err := result.RowsAffected()
	if err != nil || changed == 0 {
		return errors.Join(err)
	}

	return markMissing(ctx, transaction, start, stream)
}
