// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/port"
	model "go.tbhb.dev/afakt/internal/domain/workload"
)

var errLost = fmt.Errorf("lost, with its disks kept: %w", model.ErrStopped)

// MarkLost journals and saves the loss. Mark #510's rows here once written.
func MarkLost(ctx context.Context, workloads *Workloads, lost func(id string) bool) error {
	err := workloads.Store.WithOwnership(ctx, func(snapshot port.Ownership) error {
		for _, record := range snapshot.Workloads {
			if !lost(record.ID) || record.Lost || record.Released {
				continue
			}

			var lease model.Lease

			lease.ID, lease.Generation, lease.State = record.ID, record.Generation, model.Terminated

			record.Lost = true

			err := workloads.Leases.RecordLease(ctx, lease, model.Crash)
			if err == nil {
				_, err = snapshot.Store.SaveWorkload(ctx, record)
			}

			if err != nil {
				return errors.Join(err)
			}
		}

		return nil
	})

	return errors.Join(err)
}

func current(w execution.Workload) string {
	if len(w.LaunchIDs) == 0 {
		return ""
	}

	return w.LaunchIDs[len(w.LaunchIDs)-1]
}

func owner(w execution.Workload) model.Owner {
	return model.Owner{WorkloadID: w.ID, Generation: w.Generation}
}

var errBusy = errors.New("workload busy")

func claim(
	ctx context.Context,
	snapshot port.Ownership,
	workloadID, expected string,
	spec *model.WorkloadSpec,
) error {
	record, err := snapshot.Store.Workload(ctx, workloadID)
	if err != nil {
		return fmt.Errorf("inventory: %w", err)
	}

	launch, err := snapshot.Store.Launch(ctx, current(record))
	if err != nil {
		return fmt.Errorf("owner: %w", err)
	}

	if record.Released || launch.WorkloadID != workloadID ||
		record.Workspace.Busy != (launch.Phase != execution.Ended) {
		return errBusy
	}

	if expected != "" &&
		(expected != current(record) || !record.Workspace.Busy || record.Releasing) {
		return errBusy
	}

	record.Generation++
	spec.Owner = owner(record)
	_, err = snapshot.Store.SaveWorkload(ctx, record)

	return errors.Join(err)
}
