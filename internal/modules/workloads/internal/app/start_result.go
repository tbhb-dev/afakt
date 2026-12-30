// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// RecordOutcome stores how a main process ended. The start stays claimed and
// keeps its room, because its virtual machine may still exist. The first outcome
// stays.
func (c Claims) RecordOutcome(ctx context.Context, report workloads.OutcomeReport) error {
	return c.held(ctx, domain.ResultMessage, report.Claim,
		func(ctx context.Context, _ domain.WorkerRow, _ workloads.WorkloadRecord,
			start domain.StartRecord,
		) error {
			after, changed := domain.RecordOutcome(start, report.Result)
			if !changed {
				return nil
			}

			return c.store.SaveStart(ctx, after)
		})
}

// ConfirmEnd ends a claimed start in one transaction. It stores the outcome if
// there's none yet, closes both output streams and ends the start, which gives
// its room back, and its workload has exited. A repeated end changes nothing.
func (c Claims) ConfirmEnd(ctx context.Context, report workloads.EndReport) error {
	return c.held(ctx, domain.ResultMessage, report.Claim,
		func(ctx context.Context, _ domain.WorkerRow, workload workloads.WorkloadRecord,
			start domain.StartRecord,
		) error {
			after, changed := domain.End(
				start, domain.Confirmed(report.Result, report.CreationMarker), time.Now(),
			)
			if !changed {
				return nil
			}

			return saveStart(ctx, c.store, workload, after)
		})
}
