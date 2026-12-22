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

	item := record.Workload
	if item.State == workload.Idle {
		return nil
	}

	if item.State != workload.WorkloadProvisioning {
		//nolint:wrapcheck // Preserve Temporal failure type.
		return temporal.NewNonRetryableApplicationError("cannot create", string(item.State), nil)
	}

	previous := item.Owner()
	item.Generation++

	err = a.Store.UpdateWorkloadState(
		context.WithoutCancel(ctx), previous, item.State, item.State, item.Generation,
	)
	if err != nil {
		return fmt.Errorf("claim workload: %w", err)
	}

	return a.boot(ctx, item)
}

func (a ResourceWorkloads) ensure(
	ctx context.Context,
	request workload.Resource,
) (workload.Resource, error) {
	record, err := a.Store.ReadWorkload(ctx, request.Workload.ID)
	if !errors.Is(err, sql.ErrNoRows) {
		return record, errors.Join(err)
	}

	item := &request.Workload
	item.State, item.Generation = workload.WorkloadProvisioning, 0

	labels := map[string]string{}
	maps.Copy(labels, item.Spec.Labels)
	labels["afakt.workload"], labels["afakt.resource"] = item.ID, "true"
	item.Spec.Labels = labels

	err = a.Store.InsertWorkload(ctx, request)
	if err != nil {
		return request, fmt.Errorf("insert workload: %w", err)
	}

	return request, nil
}

func (a ResourceWorkloads) boot(ctx context.Context, item workload.Workload) error {
	owner := item.Owner()
	item.Spec.Owner = owner

	if a.Provider == nil {
		return a.fail(context.WithoutCancel(ctx), item, nil, workload.ErrUnsupported)
	}

	guest, err := a.Provider.Launch(ctx, item.Spec)
	if err == nil {
		if guest == nil {
			err = workload.ErrStopped
		} else {
			err = guest.Health(ctx)
		}
	}

	if err == nil {
		err = a.Store.UpdateWorkloadState(ctx, owner, item.State, workload.Idle, owner.Generation)
		if err == nil {
			return nil
		}
	}

	return a.fail(context.WithoutCancel(ctx), item, guest, err)
}

func (a ResourceWorkloads) fail(
	ctx context.Context,
	item workload.Workload,
	guest port.Guest,
	cause error,
) error {
	got, err := a.Store.ReadWorkload(ctx, item.ID)
	if err != nil || got.Workload.Owner() != item.Owner() || got.Workload.State != item.State {
		return errors.Join(cause, err, workload.ErrStaleGeneration)
	}

	// A failed launch can leave a supervisor booting. Keep its row for a retry.
	if guest == nil && !errors.Is(cause, workload.ErrUnsupported) {
		return cause
	}

	if guest != nil {
		err = guest.Kill(ctx)
		if err != nil {
			return errors.Join(cause, err)
		}
	}

	err = a.Store.UpdateWorkloadState(ctx, item.Owner(), item.State, workload.Lost, item.Generation)
	if err != nil {
		return errors.Join(cause, err)
	}

	//nolint:wrapcheck // Preserve Temporal failure type.
	return temporal.NewNonRetryableApplicationError("workload boot failed", "boot-failed", cause)
}

func createHeartbeat(ctx context.Context) {
	const interval = 5 * time.Second

	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
			activity.RecordHeartbeat(ctx)
		}
	}
}
