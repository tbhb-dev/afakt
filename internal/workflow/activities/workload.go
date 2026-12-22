// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/port"
	model "go.tbhb.dev/afakt/internal/domain/workload"
)

// Workloads owns provisioning and the live sessions of one embedded worker.
type Workloads struct {
	Store      port.AgentStore
	VMProvider port.VMProvider
	Leases     port.LeaseStore

	mu       sync.Mutex
	sessions map[string]*workload.Session
}

// OpenWorkload binds a recovered supervisor to the embedded worker.
func OpenWorkload(
	ctx context.Context,
	workloads *Workloads,
	spec model.WorkloadSpec,
	expected string,
) error {
	workloadID := spec.Labels["afakt.workload"]

	err := workloads.Store.WithOwnership(ctx, func(snapshot port.Ownership) error {
		if slices.ContainsFunc(snapshot.Workloads, func(w execution.Workload) bool {
			return w.ID == workloadID && w.Lost
		}) {
			return errLost
		}

		return claim(ctx, snapshot, workloadID, expected, &spec)
	})
	if err != nil {
		return fmt.Errorf("claim: %w", err)
	}

	var limits workload.Limits

	session, err := workload.Create(
		ctx,
		workloads.VMProvider,
		workloads.Leases,
		workloadID,
		spec.Owner.Generation,
		spec,
		limits,
	)
	if err != nil {
		return fmt.Errorf("boot workload: %w", err)
	}

	workloads.mu.Lock()
	defer workloads.mu.Unlock()

	if workloads.sessions == nil {
		workloads.sessions = make(map[string]*workload.Session)
	}

	if old := workloads.sessions[workloadID]; old != nil &&
		old.Owner().Generation >= spec.Owner.Generation {
		return errBusy
	}

	workloads.sessions[workloadID] = session

	return nil
}
