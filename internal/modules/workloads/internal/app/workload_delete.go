// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The server's side of a deletion. It's stored before anything happens, and the
// server finishes it itself: as instances end, and as workers say what they removed.

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// DeletionStore is what a deletion reads and writes besides what a stop does.
type DeletionStore interface {
	StopStore

	// GetWorkloadsByIDs is that of [RecordStore].
	GetWorkloadsByIDs(ctx context.Context, projectID string, ids []string) (
		[]workloads.WorkloadRecord, error)
	// LockOpenInstance is that of [RemovalStore].
	LockOpenInstance(ctx context.Context, workloadID string) (domain.InstanceRecord, bool, error)
	// Deletions returns the oldest deletions that the worker has yet to confirm,
	// at most [workloads.MaxDeletions].
	Deletions(ctx context.Context, workerID string) ([]workloads.Deletion, error)
}

// DeleteWorkload stores that a workload of a project is to be deleted. From then on,
// no instance of it can be claimed and it gets no credential. A claimed instance is
// marked to stop without a grace period. A workload that no worker has claimed, or
// whose worker is removed, is terminated at once. The record of the latter keeps
// that its files may still be there. It's safe to repeat, and asks again after a
// deletion that left files. It fails with
// [workloads.ErrWorkloadNotFound].
func (s *ReportService) DeleteWorkload(ctx context.Context, projectID, workloadID string) error {
	for {
		var notice workloads.Notice

		err := s.store.InTx(ctx, func(ctx context.Context) error {
			var err error

			notice, err = deleteLocked(ctx, s.store, projectID, workloadID)

			return err
		})
		if errors.Is(err, errMoved) && ctx.Err() == nil {
			continue
		}

		if err != nil {
			return errors.Join(err)
		}

		if notice.Number > 0 {
			s.notify(notice)
		}

		return nil
	}
}

// deletable is a workload that somebody wants deleted, with its worker's row and its
// open instance, all locked.
type deletable struct {
	workload workloads.WorkloadRecord
	worker   domain.WorkerRow // Without a worker, its ID is empty.
	instance domain.InstanceRecord
	open     bool
}

// workerOf is the worker that can have files of a workload: the one that has claimed
// it, and otherwise the one of its instance's reservation.
func workerOf(workload workloads.WorkloadRecord, instanceWorker string) string {
	if workload.WorkerID != "" {
		return workload.WorkerID
	}

	return instanceWorker
}

// lockDeletable takes the locks in their order: the worker, the workload, the
// instance. Which worker it is shows only without the locks, so it fails with
// errMoved if that has changed once they're held.
func lockDeletable(
	ctx context.Context, store DeletionStore, projectID, workloadID string,
) (deletable, error) {
	var found deletable

	seen, firstID, err := unlocked(ctx, store, projectID, workloadID)
	if err != nil {
		return found, err
	}

	if seen != "" {
		found.worker, err = store.LockWorker(ctx, seen)
	}

	if err == nil {
		found.workload, err = store.LockWorkload(ctx, workloadID)
	}

	if err == nil {
		found.instance, found.open, err = store.LockOpenInstance(ctx, workloadID)
	}

	if err == nil && !found.open {
		found.instance.Instance, err = store.ReadInstance(ctx, projectID, workloadID, firstID)
	}

	if err != nil {
		return found, errors.Join(err)
	}

	if workerOf(found.workload, found.instance.WorkerID) != seen {
		return found, errMoved
	}

	return found, nil
}

// unlocked reads which worker can have files of a workload, and the ID of its
// first instance.
func unlocked(
	ctx context.Context, store DeletionStore, projectID, workloadID string,
) (string, string, error) {
	records, err := store.GetWorkloadsByIDs(ctx, projectID, []string{workloadID})
	if err != nil {
		return "", "", errors.Join(err)
	}

	if len(records) == 0 {
		return "", "", workloads.ErrWorkloadNotFound
	}

	first, err := store.ReadInstance(ctx, projectID, workloadID, records[0].FirstInstanceID)
	if err != nil {
		return "", "", errors.Join(err)
	}

	return workerOf(records[0], first.WorkerID), records[0].FirstInstanceID, nil
}

func deleteLocked(
	ctx context.Context, store DeletionStore, projectID, workloadID string,
) (workloads.Notice, error) {
	var none workloads.Notice

	found, err := lockDeletable(ctx, store, projectID, workloadID)
	if err != nil {
		return none, err
	}

	now := time.Now()

	requested, changed := domain.RequestDeletion(found.workload, now)
	if !changed {
		return none, nil
	}

	if found.open {
		err = store.SaveWorkload(ctx, requested)
		if err != nil {
			return none, errors.Join(err)
		}

		// Without a grace period: the files of the workload go anyway.
		return stopHeld(ctx, store, requested, found.instance, 0)
	}

	if found.worker.Removed {
		return none, errors.Join(store.SaveWorkload(ctx, domain.Abandon(requested, now)))
	}

	holder, reserver := requested.WorkerID, found.instance.WorkerID

	released, notice, err := release(ctx, store, requested, holder, reserver, now)
	if err != nil {
		return none, err
	}

	return notice, errors.Join(store.SaveWorkload(ctx, released))
}

// ConfirmDeletion stores what a worker says became of a deletion, if the worker
// reported with this run last. A repeated or outdated word changes nothing.
func (c Claims) ConfirmDeletion(ctx context.Context, report workloads.DeletionReport) error {
	return c.store.InTx(ctx, func(ctx context.Context) error {
		_, err := c.sender(ctx, report.WorkerID, func(run int64) bool { return report.Run == run })
		if err != nil {
			return err
		}

		workload, err := c.store.LockWorkload(ctx, report.WorkloadID)
		if err != nil {
			return errors.Join(err)
		}

		confirmed, counts := domain.ConfirmDeletion(workload, report, time.Now())
		if !counts {
			return nil
		}

		return errors.Join(c.store.SaveWorkload(ctx, confirmed))
	})
}
