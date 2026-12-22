// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"go.temporal.io/sdk/activity"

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

// ProvisionWorkload records both links before any guest can start.
func (a *Workloads) ProvisionWorkload(
	ctx context.Context,
	launchID string,
) (execution.AgentLaunch, error) {
	var launch execution.AgentLaunch
	if a.VMProvider == nil {
		return launch, model.ErrUnsupported
	}

	beating, stop := context.WithCancel(ctx)
	defer stop()

	go beat(beating)

	err := a.Store.WithOwnership(ctx, func(snapshot port.Ownership) error {
		var err error

		launch, err = link(ctx, snapshot, launchID)

		return err
	})
	if err != nil {
		return launch, fmt.Errorf("link: %w", err)
	}

	session := a.session(launch.WorkloadID)
	if session != nil {
		record, err := a.Store.Workload(ctx, launch.WorkloadID)
		if err != nil || session.Owner() != owner(record) {
			return launch, errors.Join(errBusy, err)
		}

		return launch, nil
	}

	var spec model.WorkloadSpec

	spec.Labels = map[string]string{"afakt.workload": launch.WorkloadID}
	spec.ImageRef, spec.Resources, spec.Egress = launch.Spec.Image, launch.Spec.Resources, model.EgressDenied

	return launch, OpenWorkload(ctx, a, spec, launchID)
}

// beat tells Temporal that a long provisioning is alive until ctx ends.
func beat(ctx context.Context) {
	const every = time.Second // The worker throttles what it sends.

	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Tests call ProvisionWorkload outside Temporal.
			if activity.IsActivity(ctx) {
				activity.RecordHeartbeat(ctx)
			}
		}
	}
}

// OpenWorkload binds a newly provisioned or recovered supervisor to the embedded worker.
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

// ReleaseWorkload terminates an idle guest on explicit request.
func (a *Workloads) ReleaseWorkload(ctx context.Context, workloadID string) error {
	workload, err := a.Store.Workload(ctx, workloadID)
	if err != nil {
		return fmt.Errorf("load workload: %w", err)
	}

	if workload.Released {
		return nil
	}

	if workload.Workspace.Busy {
		return errBusy
	}

	session := a.session(workloadID)
	if session == nil || session.Owner() != owner(workload) {
		return model.ErrStopped
	}

	workload.Releasing = true

	_, err = a.Store.SaveWorkload(ctx, workload)
	if err != nil {
		return fmt.Errorf("claim release: %w", err)
	}

	err = session.Terminate(ctx)
	if err != nil {
		return fmt.Errorf("terminate: %w", err)
	}

	workload.Released = true

	_, err = a.Store.SaveWorkload(ctx, workload)
	if err != nil {
		return fmt.Errorf("record release: %w", err)
	}

	a.mu.Lock()
	delete(a.sessions, workloadID)
	a.mu.Unlock()

	return nil
}

func (a *Workloads) session(workloadID string) *workload.Session {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.sessions[workloadID]
}
