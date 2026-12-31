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
)

// nearWorker is a workload that names a worker itself or with its open instance.
type nearWorker struct {
	held workloads.HeldWorkload
	// has is [domain.HeldOn], and instances says that the open instance is the worker's.
	has, instances bool
}

// near returns, in the order of their IDs, the workloads that the server can have
// on a worker or has an instance of on it. One statement reads them at one moment.
func (s *Store) near(ctx context.Context, workerID string) ([]nearWorker, error) {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return nil, err
	}

	worker, err := s.db.PublicID("worker", key)
	if err != nil {
		return nil, err
	}

	var found []nearWorker

	err = s.each(ctx, func(rows *sql.Rows) error {
		one, err := s.scanNear(rows, worker)
		found = append(found, one)

		return err
	}, `SELECT w.id, w.name, w.phase, w.reason, w.worker_id, o.state, o.worker_id
		FROM workloads w
		LEFT JOIN workload_instances o ON o.workload_id=w.id AND o.state<>'ended'
		WHERE (w.worker_id=$1 AND w.ended_at IS NULL) OR o.worker_id=$1
		ORDER BY w.id`, key)
	if err != nil {
		return nil, fmt.Errorf("list the worker's workloads: %w", err)
	}

	return found, nil
}

func (s *Store) scanNear(rows *sql.Rows, worker string) (nearWorker, error) {
	var (
		one                           nearWorker
		record                        workloads.WorkloadRecord
		key                                   string
		name, reason, holder, state, starting sql.NullString
	)

	err := rows.Scan(&key, &name, &record.Phase, &reason, &holder, &state, &starting)
	if err != nil {
		return one, fmt.Errorf("read a workload of the worker: %w", err)
	}

	var keyErr, holderErr, instanceErr error

	one.held = workloads.HeldWorkload{
		ID: "", Name: name.String, Phase: record.Phase, Reason: reason.String,
	}
	one.held.ID, keyErr = s.db.PublicID("workload", key)

	if holder.Valid {
		record.WorkerID, holderErr = s.db.PublicID("worker", holder.String)
	}

	var open *domain.InstanceRecord

	if state.Valid {
		open = new(domain.InstanceRecord)
		open.State = workloads.InstanceState(state.String)

		if starting.Valid {
			open.WorkerID, instanceErr = s.db.PublicID("worker", starting.String)
		}
	}

	one.has = domain.HeldOn(record, open, worker)
	one.instances = open != nil && open.WorkerID == worker

	return one, errors.Join(keyErr, holderErr, instanceErr)
}

// HeldWorkloads returns the workloads that the server has on a worker, as
// [domain.HeldOn] says. It leaves none out, because somebody may decide to lose
// them by this list.
func (s *Store) HeldWorkloads(ctx context.Context, workerID string) (workloads.Held, error) {
	var held workloads.Held

	near, err := s.near(ctx, workerID)
	if err != nil {
		return held, err
	}

	for _, one := range near {
		if one.has {
			held.Workloads = append(held.Workloads, one.held)
		}
	}

	held.Total = len(held.Workloads)

	return held, nil
}

// TouchedWorkloads returns the IDs of the workloads that the removal of a worker
// can change, in order.
func (s *Store) TouchedWorkloads(ctx context.Context, workerID string) ([]string, error) {
	near, err := s.near(ctx, workerID)
	if err != nil {
		return nil, err
	}

	var ids []string

	for _, one := range near {
		if one.has || one.instances {
			ids = append(ids, one.held.ID)
		}
	}

	return ids, nil
}

// LockWorkerRevision holds the row of a worker that isn't removed and is at this
// revision.
func (s *Store) LockWorkerRevision(ctx context.Context, workerID string, revision uint64) error {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return err
	}

	return s.writeOne(ctx, workloads.ErrStale,
		"SELECT id FROM workers WHERE id=$1 AND revision=$2 AND removed_at IS NULL"+
			s.db.ForUpdate(), key, revision)
}

// MarkWorkerRemoved keeps the row of a locked worker and frees its name.
func (s *Store) MarkWorkerRemoved(ctx context.Context, workerID string, when time.Time) error {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, "UPDATE workers SET removed_at=$2, updated_at=$2 WHERE id=$1",
		key, s.db.TimeValue(when))
	if err != nil {
		return fmt.Errorf("remove the worker: %w", err)
	}

	return nil
}
