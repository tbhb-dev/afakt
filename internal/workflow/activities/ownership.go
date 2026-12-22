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
