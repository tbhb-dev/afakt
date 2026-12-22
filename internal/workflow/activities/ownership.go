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

// Charge from both directions. A legacy crash can leave just the workload link.
func available(snapshot port.Ownership, launchID string) bool {
	for _, other := range snapshot.Launches {
		if other.ID != launchID && other.Phase != execution.Queued &&
			other.Phase != execution.Ended {
			return false
		}
	}

	for _, w := range snapshot.Workloads {
		if w.Workspace.Busy && current(w) != launchID {
			return false
		}
	}

	return true
}

func current(w execution.Workload) string {
	if len(w.LaunchIDs) == 0 {
		return ""
	}

	return w.LaunchIDs[len(w.LaunchIDs)-1]
}

func owner(w execution.Workload) model.Owner {
	return model.Owner{LaunchID: current(w), Generation: w.Generation}
}

func twin(snapshot port.Ownership, key string) bool {
	for _, other := range snapshot.Launches {
		if key != "" && other.Phase != execution.Ended && other.Spec.WorkKey == key {
			return true
		}
	}

	return false
}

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

func recoverLink(snapshot port.Ownership, launch *execution.AgentLaunch) error {
	for _, record := range snapshot.Workloads {
		if current(record) == launch.ID && record.Workspace.Busy {
			if launch.WorkloadID != "" && launch.WorkloadID != record.ID {
				return errBusy
			}

			launch.WorkloadID = record.ID
		}
	}

	return nil
}

func (a *Agents) idle(ctx context.Context, snapshot port.Ownership, launchID string) error {
	for _, record := range snapshot.Workloads {
		if current(record) != launchID || !record.Workspace.Busy {
			continue
		}

		session := a.Workloads.session(record.ID)
		if session != nil && session.Owner() != owner(record) {
			return errBusy
		}

		record.Workspace.Busy = false

		_, err := snapshot.Store.SaveWorkload(ctx, record)
		if err != nil {
			return errors.Join(err)
		}
	}

	return nil
}
