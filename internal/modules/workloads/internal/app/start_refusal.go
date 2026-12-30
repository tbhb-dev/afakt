// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Refuse takes a worker's word that it doesn't take a reserved start, as
// [domain.RefuseStart] says. A repeated refusal changes nothing, and one of a
// claimed start is [workloads.ErrClaimRefused].
func (c Claims) Refuse(ctx context.Context, refusal workloads.Refusal) error {
	return c.held(ctx, domain.RefusalMessage, refusal.Claim,
		func(ctx context.Context, worker domain.WorkerRow, start domain.StartRecord) error {
			return c.store.SaveStart(ctx, domain.RefuseStart(
				start, worker.Name, refusal.Reason, refusal.Message, time.Now(),
			))
		})
}
