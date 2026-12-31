// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Refuse takes a worker's word that it doesn't take a reserved instance, as
// [domain.RefuseInstance] says. A repeated refusal changes nothing, and one of a
// claimed instance is [workloads.ErrClaimRefused].
func (c Claims) Refuse(ctx context.Context, refusal workloads.Refusal) error {
	var notice workloads.Notice

	err := c.held(ctx, domain.RefusalMessage, refusal.Claim,
		func(ctx context.Context, worker domain.WorkerRow, workload workloads.WorkloadRecord,
			instance domain.InstanceRecord,
		) error {
			var err error

			notice, err = saveInstance(ctx, c.store, workload, domain.RefuseInstance(
				instance, worker.Name, refusal.Reason, refusal.Message, time.Now(),
			))

			return err
		})
	if err != nil {
		return err
	}

	c.wake(notice)

	return nil
}
