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

// heldBy holds for a workload that the server still has on the worker $1: it
// hasn't ended, and its disks are there or its start is claimed there.
const heldBy = `state NOT IN ('terminated','lost') AND (worker_id=$1 OR EXISTS
	(SELECT 1 FROM workload_starts s WHERE s.workload_id=workloads.id AND s.worker_id=$1
	AND s.state='claimed'))`

// touchedBy lists the workloads that the removal of the worker $1 changes, in
// the order of their IDs.
const touchedBy = "SELECT id FROM workloads WHERE (" + heldBy + ") OR EXISTS (SELECT 1 " +
	"FROM workload_starts s WHERE s.workload_id=workloads.id AND s.worker_id=$1 " +
	"AND s.state<>'ended') ORDER BY id"

// isHeld counts the workload $2 if the server still has it on the worker $1.
const isHeld = "SELECT count(*) FROM workloads WHERE id=$2 AND " + heldBy

// querier is a database or a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// HeldWorkloads returns the workloads that the server has on a worker. It leaves
// none out, because somebody may decide to lose them by this list.
func (s Store) HeldWorkloads(ctx context.Context, workerID string) (worker.Held, error) {
	key, err := s.database.ID("worker", workerID)
	if err != nil {
		return worker.Held{}, err
	}

	return s.held(ctx, s.database.DB, key)
}

func (s Store) held(ctx context.Context, from querier, key string) (worker.Held, error) {
	var held worker.Held

	// One statement counts and lists at one moment.
	rows, err := from.QueryContext(ctx, `SELECT id, name, state, count(*) OVER ()
		FROM workloads WHERE `+heldBy+" ORDER BY id", key)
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
			one.ID, err = s.database.PublicID("workload", one.ID)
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
// removed. While the server has workloads on it, it fails with a
// [worker.HasWorkloadsError], unless force marks each of them as lost, which it
// returns. It also ends each start that waits for this worker without a claim.
// No file is deleted.
func (s Store) RemoveWorker(
	ctx context.Context, identifier string, revision uint64, force bool,
) (worker.Held, error) {
	var lost worker.Held

	key, err := s.database.ID("worker", identifier)
	if err != nil {
		return lost, err
	}

	err = s.database.Transaction(ctx, func(transaction *sql.Tx) error {
		err := s.lockRevision(ctx, transaction, key, revision)
		if err != nil {
			return err
		}

		lost, err = s.held(ctx, transaction, key)
		if err != nil {
			return err
		}

		if lost.Total > 0 && !force {
			return &worker.HasWorkloadsError{Held: lost}
		}

		err = s.endOn(ctx, transaction, key)
		if err != nil {
			return err
		}

		_, err = transaction.ExecContext(ctx,
			"UPDATE workers SET removed_at=$2, updated_at=$2 WHERE id=$1",
			key, s.database.TimeValue(time.Now()))
		if err != nil {
			return fmt.Errorf("remove the worker: %w", err)
		}

		return nil
	})
	if err != nil {
		return worker.Held{}, err
	}

	return lost, nil
}

// endOn ends what the worker still has, once the removal holds its row. It locks
// the workloads in the order of their IDs. The caller has refused the removal if
// there's a workload to lose and no force.
func (s Store) endOn(ctx context.Context, transaction *sql.Tx, key string) error {
	workloads, err := keys(ctx, transaction, touchedBy, key)
	if err != nil {
		return err
	}

	for _, id := range workloads {
		err = s.lockWorkload(ctx, transaction, id)
		if err == nil {
			err = s.endStarts(ctx, transaction, key, id)
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// endStarts ends the open start of a locked workload, and marks the workload as
// lost if the worker has it.
func (s Store) endStarts(ctx context.Context, transaction *sql.Tx, key, parent string) error {
	var here int

	err := transaction.QueryRowContext(ctx, isHeld, key, parent).Scan(&here)
	if err != nil {
		return fmt.Errorf("read a workload of the worker: %w", err)
	}

	err = s.endOpenStart(ctx, transaction, key, parent, here > 0)
	if err != nil || here == 0 {
		return err
	}

	_, err = transaction.ExecContext(ctx, `UPDATE workloads SET state='lost', reason=$2,
		ended_at=$3, revision=revision+1 WHERE id=$1`,
		parent, worker.Unconfirmed, s.database.TimeValue(time.Now()))
	if err != nil {
		return fmt.Errorf("mark the workload as lost: %w", err)
	}

	return nil
}

// endOpenStart ends a claimed start of the worker as lost. A start without a
// claim ends if it names the worker, or if its workload goes away with it.
func (s Store) endOpenStart(
	ctx context.Context, transaction *sql.Tx, key, parent string, goes bool,
) error {
	var (
		start, state string
		holder       sql.NullString
	)

	err := transaction.QueryRowContext(ctx, `SELECT id, state, worker_id FROM workload_starts
		WHERE workload_id=$1 AND state<>'ended'`+s.database.ForUpdate(), parent).
		Scan(&start, &state, &holder)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("lock the open start: %w", err)
	case workload.StartState(state) == workload.StartClaimed && holder.String == key:
		return s.lose(ctx, transaction, absentStart{key: start, parent: parent},
			worker.Unconfirmed)
	case holder.String == key || goes:
		return s.failUnclaimed(ctx, transaction, start, worker.NoWorkerFits)
	default:
		return nil
	}
}

// failUnclaimed ends a start that no worker has claimed as failed for this
// reason. No virtual machine can exist for it, so its output is empty.
func (s Store) failUnclaimed(
	ctx context.Context, transaction *sql.Tx, start, reason string,
) error {
	for _, stream := range []workload.Stream{workload.Stdout, workload.Stderr} {
		err := s.sealStream(ctx, transaction, start, stream, 0, false)
		if err != nil {
			return err
		}
	}

	_, err := transaction.ExecContext(ctx, `UPDATE workload_starts SET state='ended',
		outcome=$2, reason=$3, ended_at=$4, had_creation_marker=$5, revision=revision+1
		WHERE id=$1`,
		start, worker.Failed, reason, s.database.TimeValue(time.Now()), false)
	if err != nil {
		return fmt.Errorf("end the start without a claim: %w", err)
	}

	return nil
}

// keys returns the IDs that a query lists, in the database's spelling.
func keys(ctx context.Context, from querier, query string, args ...any) ([]string, error) {
	rows, err := from.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list IDs: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var found []string

	for rows.Next() {
		var key string

		err = rows.Scan(&key)
		if err != nil {
			return nil, fmt.Errorf("read an ID: %w", err)
		}

		found = append(found, key)
	}

	return found, errors.Join(rows.Err())
}

// lockRevision holds the row of a worker that isn't removed and is at this
// revision.
func (s Store) lockRevision(
	ctx context.Context, transaction *sql.Tx, key string, revision uint64,
) error {
	query := "SELECT id FROM workers WHERE id=$1 AND revision=$2 AND removed_at IS NULL" +
		s.database.ForUpdate()

	return dialect.WriteOne(transaction.QueryRowContext(ctx, query, key, revision), worker.ErrStale)
}
