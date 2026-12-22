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

	stored := record.Workload
	if stored.State == workload.Idle {
		return nil
	}

	if stored.State != workload.WorkloadProvisioning {
		return temporal.NewNonRetryableApplicationError( //nolint:wrapcheck // Preserve Temporal failure type.
			"workload cannot be created", string(stored.State), nil,
		)
	}

	previous := stored.Owner()
	stored.Generation++
	err = a.Store.UpdateWorkloadState(
		context.WithoutCancel(ctx), previous, stored.State, stored.State, stored.Generation,
	)
	if err != nil {
		return fmt.Errorf("claim workload: %w", err)
	}

	return a.boot(ctx, stored)
}

func (a ResourceWorkloads) ensure(ctx context.Context, request workload.Resource) (workload.Resource, error) {
	record, err := a.Store.ReadWorkload(ctx, request.Workload.ID)
	if !errors.Is(err, sql.ErrNoRows) {
		return record, errors.Join(err)
	}

	stored := &request.Workload
	stored.State, stored.Generation = workload.WorkloadProvisioning, 0

	labels := map[string]string{}
	maps.Copy(labels, stored.Spec.Labels)
	labels["afakt.workload"], labels["afakt.resource"] = stored.ID, "true"
	stored.Spec.Labels = labels

	err = a.Store.InsertWorkload(ctx, request)
	if err != nil {
		return request, fmt.Errorf("insert workload: %w", err)
	}

	return request, nil
}

func (a ResourceWorkloads) boot(ctx context.Context, stored workload.Workload) error {
	stored.Spec.Owner = stored.Owner()

	if a.Provider == nil {
		return a.fail(context.WithoutCancel(ctx), stored, nil, workload.ErrUnsupported)
	}

	guest, err := a.Provider.Launch(ctx, stored.Spec)
	if err == nil {
		if guest == nil {
			err = workload.ErrStopped
		} else {
			err = guest.Health(ctx)
		}
	}

	if err == nil {
		err = ctx.Err()
	}

	if err == nil {
		err = a.Store.UpdateWorkloadState(ctx, stored.Owner(), stored.State, workload.Idle, stored.Generation)
		if err == nil {
			return nil
		}
	}

	return a.fail(context.WithoutCancel(ctx), stored, guest, err)
}

func (a ResourceWorkloads) fail(ctx context.Context, stored workload.Workload, guest port.Guest, cause error) error {
	current, err := a.Store.ReadWorkload(ctx, stored.ID)
	if err != nil || current.Workload.Owner() != stored.Owner() || current.Workload.State != stored.State {
		return errors.Join(cause, err, workload.ErrStaleGeneration)
	}

	if guest != nil {
		err = guest.Kill(ctx)
		if err != nil {
			return errors.Join(cause, err)
		}
	}

	err = a.Store.UpdateWorkloadState(ctx, stored.Owner(), stored.State, workload.Lost, stored.Generation)
	if err != nil {
		return errors.Join(cause, err)
	}

	return temporal.NewNonRetryableApplicationError( //nolint:wrapcheck // Preserve Temporal failure type.
		"workload boot failed", "boot-failed", cause,
	)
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
