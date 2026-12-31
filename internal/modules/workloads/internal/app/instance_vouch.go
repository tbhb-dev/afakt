// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Vouch answers whether a worker may get a token for an instance, and returns what
// the token names. workerID is the one of the worker's certificate, and run is the
// run that the worker says it has.
//
// It fails with [workloads.ErrRunSuperseded] for a run that's older than the
// latest report's, and with [workloads.ErrInstanceEnded] for an instance that this
// worker had claimed and that has ended. Every other refusal is
// [workloads.ErrClaimRefused], also for an instance that doesn't exist.
func (c Claims) Vouch(
	ctx context.Context, workerID string, run int64, instanceID string,
) (workloads.Vouched, error) {
	var vouched workloads.Vouched

	err := c.store.InTx(ctx, func(ctx context.Context) error {
		worker, err := c.store.LockWorker(ctx, workerID)
		if err == nil {
			err = domain.AskerRefusal(worker, run)
		}

		if err != nil {
			return unknownAsRefused(err)
		}

		_, instance, err := c.lockInstance(ctx, instanceID)
		if err != nil {
			return unknownAsRefused(err)
		}

		vouched = workloads.Vouched{WorkloadID: instance.WorkloadID, Number: instance.Number}

		return domain.VouchRefusal(instance, worker.ID)
	})
	if err != nil {
		return workloads.Vouched{}, errors.Join(err)
	}

	return vouched, nil
}

// unknownAsRefused answers for a worker or an instance that doesn't exist as for
// one that the worker doesn't hold, so that the answer doesn't say which it is.
func unknownAsRefused(err error) error {
	if errors.Is(err, workloads.ErrWorkerNotFound) ||
		errors.Is(err, workloads.ErrWorkloadNotFound) || errors.Is(err, typeid.ErrID) {
		return workloads.ErrClaimRefused
	}

	return err
}

// Current answers, for a request that shows a token, whether the instance that the
// token names is still the right one. It only reads, without a lock, and fails with
// [workloads.ErrInstanceNotCurrent] in every other case.
func (c Claims) Current(
	ctx context.Context, workloadID string, number int64,
) (workloads.CurrentInstance, error) {
	current, err := c.store.ReadCurrentInstance(ctx, workloadID, number)
	if err != nil {
		return workloads.CurrentInstance{}, errors.Join(err)
	}

	return current, nil
}
