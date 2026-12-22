// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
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
		return final(workload.ErrTransition)
	}

	if a.Provider == nil {
		return final(workload.ErrUnsupported)
	}

	item, err = a.claim(context.WithoutCancel(ctx), item, item.State)
	if err != nil {
		return err
	}

	return a.boot(ctx, item)
}

// DestroyWorkload ends a create that failed or was cancelled. It records Lost only
// when no guest can be running: none was ever launched, or the provider confirmed
// its destruction. Until then the row stays Releasing and the workflow retries.
// A row the store refuses to insert is given up, as it never had a guest.
func (a ResourceWorkloads) DestroyWorkload(ctx context.Context, request workload.Resource) error {
	record, err := a.ensure(ctx, request)
	if err != nil {
		return a.abandon(ctx, request.Workload.ID, err)
	}

	item := record.Workload
	if item.State != workload.WorkloadProvisioning && item.State != workload.Releasing {
		return nil
	}

	// Only a claimed generation reaches Launch.
	if item.Generation > 0 {
		item, err = a.claim(ctx, item, workload.Releasing)
		if err != nil {
			return err
		}

		if a.Provider == nil {
			return fmt.Errorf("destroy guest: %w", workload.ErrUnsupported)
		}

		err = a.Provider.Discard(ctx, item.Spec)
		if err != nil {
			return fmt.Errorf("destroy guest: %w", err)
		}
	}

	return a.move(ctx, item, workload.Lost)
}

// abandon ends the cleanup of a create whose row the store keeps refusing. A
// launch needs the row, so no row means no guest.
func (a ResourceWorkloads) abandon(ctx context.Context, id string, cause error) error {
	_, err := a.Store.ReadWorkload(ctx, id)
	if errors.Is(err, sql.ErrNoRows) && activity.IsActivity(ctx) &&
		activity.GetInfo(ctx).Attempt > 2 { //nolint:mnd // Two tries ride out a blip.
		return nil
	}

	return cause
}

// claim advances the lease generation, so an earlier attempt can't write the row.
func (a ResourceWorkloads) claim(
	ctx context.Context, item workload.Workload, next workload.State,
) (workload.Workload, error) {
	previous, from := item.Owner(), item.State
	item.State, item.Generation = next, item.Generation+1
	item.Spec.Owner = item.Owner()

	err := a.Store.UpdateWorkloadState(ctx, previous, from, next, item.Generation)

	return item, errors.Join(err)
}

// move changes the item's state under its current lease generation.
func (a ResourceWorkloads) move(
	ctx context.Context,
	item workload.Workload,
	next workload.State,
) error {
	return errors.Join(
		a.Store.UpdateWorkloadState(ctx, item.Owner(), item.State, next, item.Generation),
	)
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

	return request, errors.Join(a.Store.InsertWorkload(ctx, request))
}

// boot never destroys a guest: the next attempt adopts it, or DestroyWorkload ends it.
func (a ResourceWorkloads) boot(ctx context.Context, item workload.Workload) error {
	guest, err := a.Provider.Launch(ctx, item.Spec)
	if errors.Is(err, workload.ErrUnsupported) || errors.Is(err, os.ErrExist) {
		return final(err)
	}

	if err != nil {
		return fmt.Errorf("launch: %w", err)
	}

	err = guest.Health(ctx)
	// A cancelled health check also reports a stopped guest.
	if errors.Is(err, workload.ErrStopped) && ctx.Err() == nil {
		return final(err)
	}

	if err == nil {
		err = a.move(ctx, item, workload.Idle)
	}

	return errors.Join(err)
}

// final marks a failure that another attempt can't fix.
func final(cause error) error {
	//nolint:wrapcheck // Preserve Temporal failure type.
	return temporal.NewNonRetryableApplicationError("workload boot failed", "boot-failed", cause)
}

func createHeartbeat(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second): //nolint:mnd // Well inside the heartbeat timeout.
			activity.RecordHeartbeat(ctx)
		}
	}
}
