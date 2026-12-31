// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// saveStart writes a locked start, and its locked workload if the start has
// ended and that changes it, in the caller's transaction.
func saveStart(
	ctx context.Context, store StartRows, workload workloads.WorkloadRecord,
	start domain.StartRecord,
) error {
	exited, changed := domain.ExitWorkload(workload, start)
	if changed {
		err := store.SaveWorkload(ctx, exited)
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(store.SaveStart(ctx, start))
}
