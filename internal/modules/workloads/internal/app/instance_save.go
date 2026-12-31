// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// endStore is what writing the end of an instance needs: its locks, and a number
// for the deletion that the end may bring.
type endStore interface {
	InstanceRows
	ControlNumbers
}

// saveInstance writes a locked instance, and its locked workload if the instance has
// ended and that changes it, in the caller's transaction. A workload that was to be
// deleted goes on to that here, and the notice is then the one of the deletion.
func saveInstance(
	ctx context.Context, store endStore, workload workloads.WorkloadRecord,
	instance domain.InstanceRecord,
) (workloads.Notice, error) {
	var notice workloads.Notice

	exited, changed := domain.ExitWorkload(workload, instance)
	if instance.State == workloads.InstanceEnded && domain.Unwanted(exited) {
		var err error

		// The instance's worker is the one that has claimed the workload, if any has.
		exited, notice, err = release(ctx, store, exited, exited.WorkerID, instance.WorkerID,
			instance.EndedAt)
		if err != nil {
			return notice, err
		}

		changed = true
	}

	if changed {
		err := store.SaveWorkload(ctx, exited)
		if err != nil {
			return notice, errors.Join(err)
		}
	}

	return notice, errors.Join(store.SaveInstance(ctx, instance))
}

// release moves an unwanted workload without an open instance on, as
// [domain.Release] says. A deletion that a worker has to carry out gets that
// worker's next number. The caller holds the worker's lock and writes the workload.
func release(
	ctx context.Context, store ControlNumbers, workload workloads.WorkloadRecord,
	holder, reserver string, now time.Time,
) (workloads.WorkloadRecord, workloads.Notice, error) {
	var notice workloads.Notice

	requested, _ := domain.RequestDeletion(workload, now)

	released, changed := domain.Release(requested, holder, reserver, now)
	if !changed || released.DeletionWorkerID == "" {
		return released, notice, nil
	}

	number, err := store.NextControl(ctx, released.DeletionWorkerID)
	if err != nil {
		return released, notice, errors.Join(err)
	}

	released.DeletionControl = number
	notice.WorkerID, notice.Number = released.DeletionWorkerID, number

	return released, notice, nil
}
