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

var errCandidateChanged = errors.New("the waiting instance changed before it was locked")

// ReserveNext gives workerID its oldest eligible instance if it has room. Once the
// reservation commits, its number wakes an open report of the worker.
func (s *ReportService) ReserveNext(ctx context.Context, workerID string) (bool, error) {
	for {
		var control int64

		err := s.store.InTx(ctx, func(ctx context.Context) error {
			var err error

			control, err = s.reserveLocked(ctx, workerID)

			return err
		})
		if errors.Is(err, errCandidateChanged) {
			// Another worker may have taken the candidate. Start a new
			// transaction so no lock of its workload carries over.
			continue
		}

		if err != nil || control == 0 {
			return false, err
		}

		s.notify(workloads.Notice{WorkerID: workerID, Number: control})

		return true, nil
	}
}

func (s *ReportService) reserveLocked(
	ctx context.Context, workerID string,
) (int64, error) {
	free, err := s.lockFreeSlot(ctx, workerID)
	if err != nil || !free {
		return 0, err
	}

	now := time.Now().UTC()

	instanceID, workloadID, err := s.store.OldestWaitingInstance(ctx, workerID, now)
	if err != nil || instanceID == "" {
		return 0, err
	}

	workload, err := s.store.LockWorkload(ctx, workloadID)
	if err != nil {
		return 0, err
	}

	instance, err := s.store.LockInstance(ctx, instanceID)
	if err != nil {
		return 0, err
	}

	if !domain.Reservable(workload, instance, workerID, now) {
		return 0, errCandidateChanged
	}

	control, err := s.store.NextControl(ctx, workerID)
	if err != nil {
		return 0, err
	}

	workload, instance = domain.Reserve(workload, instance, workerID, control, time.Now().UTC())

	err = s.store.SaveWorkload(ctx, workload)
	if err != nil {
		return 0, err
	}

	return control, s.store.SaveInstance(ctx, instance)
}

// lockFreeSlot checks readiness and open instances under the worker lock.
func (s *ReportService) lockFreeSlot(ctx context.Context, workerID string) (bool, error) {
	worker, err := s.store.LockWorker(ctx, workerID)
	if errors.Is(err, workloads.ErrWorkerNotFound) {
		return false, nil
	}

	if err != nil || worker.Removed {
		return false, err
	}

	record, err := s.store.ReadWorker(ctx, workerID)
	if err != nil || !hasRoom(record, time.Now(), s.version) {
		return false, err
	}

	open, err := s.store.OpenInstances(ctx, workerID)

	return len(open) == 0, err
}

func hasRoom(worker workloads.WorkerRecord, now time.Time, version string) bool {
	return !worker.Unschedulable && worker.Allocatable.Workloads > 0 &&
		worker.ConditionAt(now, version).Status == workloads.ReadyTrue
}
