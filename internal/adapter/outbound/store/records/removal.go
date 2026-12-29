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

// heldBy holds for a workload that the server still has on the worker $1: it
// hasn't ended, and its disks are there or its start is claimed there.
const heldBy = `state NOT IN ('terminated','lost') AND (worker_id=$1 OR EXISTS
	(SELECT 1 FROM workload_starts s WHERE s.workload_id=workloads.id AND s.worker_id=$1
	AND s.state='claimed'))`

// querier is a database or a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// HeldWorkloads returns the workloads that the server has on a worker, up to
// [worker.MaxListedWorkloads] of them, and how many there are.
func (s Store) HeldWorkloads(ctx context.Context, workerID string) (worker.Held, error) {
	key, err := s.databaseID("worker", workerID)
	if err != nil {
		return worker.Held{}, err
	}

	return s.held(ctx, s.db, key)
}

func (s Store) held(ctx context.Context, from querier, key string) (worker.Held, error) {
	var held worker.Held

	// One statement counts and lists at one moment.
	rows, err := from.QueryContext(ctx, `SELECT id, name, state, count(*) OVER ()
		FROM workloads WHERE `+heldBy+" ORDER BY id LIMIT $2", key, worker.MaxListedWorkloads)
	if err != nil {
		return held, fmt.Errorf("list the worker's workloads: %w", err)
	}

	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var (
			one  worker.HeldWorkload
			name sql.NullString
		)

		err = rows.Scan(&one.ID, &name, &one.State, &held.Total)
		if err == nil {
			one.ID, err = s.publicID("workload", one.ID)
		}

		if err != nil {
			return held, fmt.Errorf("read a workload of the worker: %w", err)
		}

		one.Name = name.String
		held.Workloads = append(held.Workloads, one)
	}

	return held, errors.Join(rows.Err())
}

// RemoveWorker keeps the row of a worker and frees its name. It fails with
// worker.ErrStale unless the worker with this ID is at this revision and not
// removed, and with a [worker.HasWorkloadsError] while the server has workloads
// on it.
func (s Store) RemoveWorker(ctx context.Context, identifier string, revision uint64) error {
	key, err := s.databaseID("worker", identifier)
	if err != nil {
		return err
	}

	return s.transaction(ctx, func(transaction *sql.Tx) error {
		err := s.lockRevision(ctx, transaction, key, revision)
		if err != nil {
			return err
		}

		held, err := s.held(ctx, transaction, key)
		if err != nil {
			return err
		}

		if held.Total > 0 {
			return &worker.HasWorkloadsError{Held: held}
		}

		_, err = transaction.ExecContext(ctx, "UPDATE workers SET removed_at="+s.now()+
			",updated_at="+s.now()+" WHERE id=$1", key)
		if err != nil {
			return fmt.Errorf("remove the worker: %w", err)
		}

		return nil
	})
}

// lockRevision holds the row of a worker that isn't removed and is at this
// revision.
func (s Store) lockRevision(
	ctx context.Context, transaction *sql.Tx, key string, revision uint64,
) error {
	query := "SELECT id FROM workers WHERE id=$1 AND revision=$2 AND removed_at IS NULL" +
		s.forUpdate()

	return writeOne(transaction.QueryRowContext(ctx, query, key, revision), worker.ErrStale)
}
