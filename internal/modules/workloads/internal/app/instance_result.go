// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// RecordOutcome stores how a main process ended. The instance stays claimed and
// keeps its room, because its virtual machine may still exist. The first outcome
// stays.
func (c Claims) RecordOutcome(ctx context.Context, report workloads.OutcomeReport) error {
	return c.held(ctx, domain.ResultMessage, report.Claim,
		func(ctx context.Context, _ domain.WorkerRow, _ workloads.WorkloadRecord,
			instance domain.InstanceRecord,
		) error {
			after, changed := domain.RecordOutcome(instance, report.Result)
			if !changed {
				return nil
			}

			return c.store.SaveInstance(ctx, after)
		})
}

// ConfirmEnd ends a claimed instance in one transaction. It stores the outcome if
// there's none yet, closes both output streams and ends the instance, which gives
// its room back, and its workload has exited. A repeated end changes nothing.
func (c Claims) ConfirmEnd(ctx context.Context, report workloads.EndReport) error {
	var notice workloads.Notice

	err := c.held(ctx, domain.ResultMessage, report.Claim,
		func(ctx context.Context, _ domain.WorkerRow, workload workloads.WorkloadRecord,
			instance domain.InstanceRecord,
		) error {
			after, changed := domain.End(
				instance, domain.Confirmed(report.Result, report.CreationMarker), time.Now(),
			)
			if !changed {
				return nil
			}

			var err error

			notice, err = saveInstance(ctx, c.store, workload, after)

			return err
		})
	if err != nil {
		return err
	}

	// The end can bring a deletion, which the worker's open report waits for.
	c.wake(notice)

	return nil
}
