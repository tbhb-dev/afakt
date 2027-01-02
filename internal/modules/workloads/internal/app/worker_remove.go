// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/actions"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Remove removes the worker that ref names, if it still has this ID and revision, and
// ends its open report. It fails with workloads.ErrStale if it changed or ref now means
// another worker, and with workloads.ErrWorkerNotFound if ref means none. While the
// worker has workloads, it needs force, which marks them as lost.
func (d *Directory) Remove(
	ctx context.Context, ref, identifier string, revision uint64, force bool,
) (workloads.Removal, error) {
	var lost workloads.Held

	current, err := d.seen(ctx, ref, identifier, revision)
	if err == nil {
		lost, err = d.remove(ctx, identifier, revision, force)
		err = d.orGone(ctx, identifier, err)
	}

	if err != nil {
		return workloads.Removal{}, fmt.Errorf("remove worker: %w", err)
	}

	d.reports.remove(identifier) // After the row, so that a later report finds it removed.

	return workloads.Removal{ID: identifier, Name: current.Name, Lost: lost}, nil
}

// remove keeps the row of a worker and frees its name, in one transaction. While
// the server has workloads on it, it fails with a [workloads.HasWorkloadsError],
// unless force marks each of them as lost, which it returns. It also ends each
// instance that waits for this worker without a claim. No file is deleted.
func (d *Directory) remove(
	ctx context.Context, workerID string, revision uint64, force bool,
) (workloads.Held, error) {
	var lost workloads.Held

	err := d.registry.InTx(ctx, func(ctx context.Context) error {
		err := d.registry.LockWorkerRevision(ctx, workerID, revision)
		if err != nil {
			return errors.Join(err)
		}

		lost, err = d.registry.HeldWorkloads(ctx, workerID)
		if err != nil {
			return errors.Join(err)
		}

		if lost.Total > 0 && !force {
			return &workloads.HasWorkloadsError{Held: lost}
		}

		err = d.endOn(ctx, workerID)
		if err != nil {
			return err
		}

		err = d.registry.MarkWorkerRemoved(ctx, workerID, time.Now())
		if err != nil {
			return errors.Join(err)
		}

		var record audit.Record

		record.Action, record.WorkerID, record.Actor = actions.Removed(), workerID, d.actor

		return errors.Join(d.audit.Log(ctx, record))
	})
	if err != nil {
		return workloads.Held{}, errors.Join(err)
	}

	return lost, nil
}

// endOn ends what the worker still has, once the removal holds its row. It locks
// the workloads in the order of their IDs. The caller has refused the removal if
// there's a workload to lose and no force.
func (d *Directory) endOn(ctx context.Context, workerID string) error {
	ids, err := d.registry.TouchedWorkloads(ctx, workerID)
	if err != nil {
		return errors.Join(err)
	}

	for _, id := range ids {
		record, err := d.registry.LockWorkload(ctx, id)
		if err == nil {
			err = d.endInstances(ctx, workerID, record)
		}

		if err != nil {
			return errors.Join(err)
		}
	}

	return nil
}

// endInstances ends the open instance of a locked workload, and marks the workload as
// lost if the worker has it. One that the worker doesn't have has exited.
func (d *Directory) endInstances(
	ctx context.Context, workerID string, record workloads.WorkloadRecord,
) error {
	instance, open, err := d.registry.LockOpenInstance(ctx, record.ID)
	if err != nil {
		return errors.Join(err)
	}

	var seen *domain.InstanceRecord
	if open {
		seen = &instance
	}

	goes := domain.HeldOn(record, seen, workerID)

	if open {
		err = d.endOpen(ctx, workerID, record, instance, goes)
		if err != nil {
			return err
		}
	}

	if !goes {
		return nil
	}

	record.State, record.Reason, record.EndedAt = workloads.WorkloadLost, domain.Unconfirmed, time.Now()

	return errors.Join(d.registry.SaveWorkload(ctx, record))
}

// endOpen ends the open instance of a locked workload, if the removal does. goes
// says that the workload goes with the worker. It's then lost, and its caller
// writes it.
func (d *Directory) endOpen(
	ctx context.Context, workerID string, record workloads.WorkloadRecord,
	instance domain.InstanceRecord, goes bool,
) error {
	ending, ends := domain.RemovalEnding(instance, workerID, goes)
	if !ends {
		return nil
	}

	ended, _ := domain.End(instance, ending, time.Now())
	if goes {
		return errors.Join(d.registry.SaveInstance(ctx, ended))
	}

	return saveInstance(ctx, d.registry, record, ended)
}
