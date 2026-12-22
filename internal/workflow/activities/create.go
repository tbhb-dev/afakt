// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// ResourceWorkloads creates independent resources through the workloads table.
type ResourceWorkloads struct {
	Store    port.WorkloadStore
	Provider port.VMProvider
}

// CreateWorkload provisions or adopts a supervisor on this worker.
func (a ResourceWorkloads) CreateWorkload(ctx context.Context, request workload.Resource) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if activity.IsActivity(ctx) {
		go createHeartbeat(ctx)
	}

	record, err := a.ensure(context.WithoutCancel(ctx), request)
	if err != nil {
		return err
	}

	w := record.Workload
	if w.State == workload.Idle {
		return nil
	}

	if w.State != workload.WorkloadProvisioning {
		return temporal.NewNonRetryableApplicationError("workload cannot be created", string(w.State), nil)
	}

	// Each attempt claims a new generation. The provider adopts a matching live
	// supervisor when the previous activity did not finish.
	previous := w.Owner()
	w.Generation++
	err = a.Store.UpdateWorkloadState(context.WithoutCancel(ctx), previous, w.State, w.State, w.Generation)
	if err != nil {
		return fmt.Errorf("claim workload: %w", err)
	}

	return a.boot(ctx, w)
}

func (a ResourceWorkloads) ensure(ctx context.Context, request workload.Resource) (workload.Resource, error) {
	record, err := a.Store.ReadWorkload(ctx, request.Workload.ID)
	if !errors.Is(err, sql.ErrNoRows) {
		return record, errors.Join(err)
	}

	w := &request.Workload
	w.State, w.Generation = workload.WorkloadProvisioning, 0
	w.Spec.Owner = workload.Owner{}
	w.Spec.Labels = maps.Clone(w.Spec.Labels)
	if w.Spec.Labels == nil {
		w.Spec.Labels = make(map[string]string)
	}

	w.Spec.Labels["afakt.workload"] = w.ID
	w.Spec.Labels["afakt.resource"] = "true"

	err = a.Store.InsertWorkload(ctx, request)
	if err != nil {
		return request, fmt.Errorf("insert workload: %w", err)
	}

	return request, nil
}

func (a ResourceWorkloads) boot(ctx context.Context, w workload.Workload) error {
	w.Spec.Owner = w.Owner()

	var guest port.Guest

	var err error = workload.ErrUnsupported
	if a.Provider != nil {
		guest, err = a.Provider.Launch(ctx, w.Spec)
	}

	if guest == nil && err == nil {
		err = workload.ErrStopped
	}

	if guest != nil && err == nil {
		err = guest.Health(ctx)
	}

	if err == nil {
		err = ctx.Err()
	}

	if err == nil {
		err = a.Store.UpdateWorkloadState(ctx, w.Owner(), w.State, workload.Idle, w.Generation)
		if err == nil {
			return nil
		}
	}

	return a.fail(context.WithoutCancel(ctx), w, guest, err)
}

func (a ResourceWorkloads) fail(ctx context.Context, w workload.Workload, guest port.Guest, cause error) error {
	current, err := a.Store.ReadWorkload(ctx, w.ID)
	if err != nil || current.Workload.Owner() != w.Owner() || current.Workload.State != w.State {
		return errors.Join(cause, err, workload.ErrStaleGeneration)
	}

	if guest != nil {
		err = guest.Kill(ctx)
		if err != nil {
			return errors.Join(cause, err)
		}
	}

	err = a.Store.UpdateWorkloadState(ctx, w.Owner(), w.State, workload.Lost, w.Generation)
	if err != nil {
		return errors.Join(cause, err)
	}

	return temporal.NewNonRetryableApplicationError("workload boot failed", "boot-failed", cause)
}

func createHeartbeat(ctx context.Context) {
	const interval = 5 * time.Second

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			activity.RecordHeartbeat(ctx)
		}
	}
}
