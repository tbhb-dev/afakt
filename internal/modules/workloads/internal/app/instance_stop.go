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

// errMoved means that an instance got or lost its worker before its locks were held.
var errMoved = errors.New("the instance's worker changed")

type stopKeys struct{ project, workload, instance string }

// stopInstance marks an instance of a workload so that it stops, with signal and
// then KILL after grace. The mark stays, and a second stop changes nothing but a
// shorter grace. An instance without a claim ends at once.
// A claimed one keeps its room until its worker confirms the end, and the notice
// has the control number that the worker learns the stop with.
func stopInstance(
	ctx context.Context, store StopStore, keys stopKeys, signal workloads.Signal,
	grace time.Duration,
) (workloads.Notice, error) {
	var notice workloads.Notice

	// The worker's lock comes first, and only the instance says which one that is.
	for {
		err := store.InTx(ctx, func(ctx context.Context) error {
			var err error

			notice, err = stopLocked(ctx, store, keys, signal, grace)

			return err
		})
		if errors.Is(err, errMoved) && ctx.Err() == nil {
			continue
		}

		if err != nil {
			return workloads.Notice{}, errors.Join(err)
		}

		return notice, nil
	}
}

func stopLocked(
	ctx context.Context, store StopStore, keys stopKeys, signal workloads.Signal,
	grace time.Duration,
) (workloads.Notice, error) {
	var notice workloads.Notice

	seen, err := store.ReadInstance(ctx, keys.project, keys.workload, keys.instance)
	if err == nil && seen.WorkerID != "" {
		_, err = store.LockWorker(ctx, seen.WorkerID)
	}

	var workload workloads.WorkloadRecord

	if err == nil {
		workload, err = store.LockWorkload(ctx, keys.workload)
	}

	var instance domain.InstanceRecord

	if err == nil {
		instance, err = store.LockInstance(ctx, keys.instance)
	}

	switch {
	case err != nil:
		return notice, errors.Join(err)
	case instance.WorkerID != seen.WorkerID:
		return notice, errMoved
	}

	return stopHeld(ctx, store, workload, instance, signal, grace)
}

// stopHeld writes what a stop does to a locked instance.
func stopHeld(
	ctx context.Context, store StopStore, workload workloads.WorkloadRecord,
	instance domain.InstanceRecord, signal workloads.Signal, grace time.Duration,
) (workloads.Notice, error) {
	var notice workloads.Notice

	action := domain.StopOf(instance, grace)
	switch action {
	case domain.StopMarks, domain.StopShortens:
		number, err := store.NextControl(ctx, instance.WorkerID)
		if err != nil {
			return notice, err
		}

		notice = workloads.Notice{WorkerID: instance.WorkerID, Number: number}

		if action == domain.StopShortens {
			return notice, store.SaveInstance(ctx, domain.ShortenStop(instance, number, grace))
		}

		return notice, store.SaveInstance(ctx,
			domain.MarkStop(instance, number, signal, grace, time.Now()))
	case domain.StopEnds:
		ended, _ := domain.End(instance, domain.StopUnclaimed(grace), time.Now())

		return notice, saveInstance(ctx, store, workload, ended)
	case domain.StopNothing:
	}

	return notice, nil
}
