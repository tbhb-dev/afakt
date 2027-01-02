// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// saveInstance writes a locked instance, and its locked workload if the instance has
// ended and that changes it, in the caller's transaction.
func saveInstance(
	ctx context.Context, store InstanceRows, workload workloads.WorkloadRecord,
	instance domain.InstanceRecord,
) error {
	exited, changed := domain.ExitWorkload(workload, instance)
	if changed {
		err := store.SaveWorkload(ctx, exited)
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(store.SaveInstance(ctx, instance))
}
