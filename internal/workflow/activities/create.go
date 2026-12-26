// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// ResourceWorkloads creates independent resources through the workloads table.
type ResourceWorkloads struct {
	Store    port.WorkloadStore
	Provider port.VMProvider
}

// CreateWorkload provisions or adopts a supervisor on this worker.
func (a ResourceWorkloads) CreateWorkload(ctx context.Context, request workload.Resource) error {
	go createHeartbeat(ctx)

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

	guest, err := a.boot(ctx, item)
	if err != nil {
		a.withdraw(context.WithoutCancel(ctx), item, guest)
	}

	return err
}

// DestroyWorkload ends a create that failed or was cancelled. It records Lost only
// when it leaves no guest: none was ever launched, or the provider confirmed its
// destruction. Until then the row stays Terminating and the workflow retries. An
// attempt that launches its guest later ends it in withdraw.
// A row the store refuses to insert is given up, as it never had a guest.
func (a ResourceWorkloads) DestroyWorkload(ctx context.Context, request workload.Resource) error {
	record, err := a.ensure(ctx, request)
	if err != nil {
		return a.abandon(ctx, request.Workload.ID, err)
	}

	item := record.Workload
	if item.State != workload.WorkloadProvisioning && item.State != workload.WorkloadTerminating {
		return nil
	}

	// Only a claimed generation reaches Launch.
	if item.Generation > 0 {
		item, err = a.claim(ctx, item, workload.WorkloadTerminating)
		if err != nil {
			return err
		}

		if a.Provider == nil {
			return fmt.Errorf("destroy guest: %w", workload.ErrUnsupported)
		}

		err = a.Provider.Discard(ctx, item.Spec)
		if err != nil {
			slog.WarnContext(ctx, "destroy failed: cleanup will retry",
				"workload", item.ID, "reason", err)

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
		activity.GetInfo(ctx).Attempt > 2 {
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
	ctx context.Context, w workload.Workload, next workload.State,
) error {
	return errors.Join(a.Store.UpdateWorkloadState(ctx, w.Owner(), w.State, next, w.Generation))
}

func (a ResourceWorkloads) ensure(
	ctx context.Context, request workload.Resource,
) (workload.Resource, error) {
	record, err := a.Store.ReadWorkload(ctx, request.Workload.ID)
	if !errors.Is(err, sql.ErrNoRows) {
		return record, errors.Join(err)
	}

	item := &request.Workload

	labels := map[string]string{}
	maps.Copy(labels, item.Spec.Labels)
	labels["afakt.workload"], labels["afakt.resource"] = item.ID, "true"
	item.State, item.Generation, item.Spec.Labels = workload.WorkloadProvisioning, 0, labels

	return request, errors.Join(a.Store.InsertWorkload(ctx, request))
}

// boot never destroys a guest, and returns the one that it launched even if it fails.
//
//nolint:ireturn // The provider returns the guest port.
func (a ResourceWorkloads) boot(ctx context.Context, item workload.Workload) (port.Guest, error) {
	guest, err := a.Provider.Launch(ctx, item.Spec)
	// The image stage has its own tries, so another attempt would repeat its downloads.
	if errors.Is(err, workload.ErrUnsupported) || errors.Is(err, workload.ErrImage) ||
		errors.Is(err, os.ErrExist) {
		return nil, final(err)
	}

	if err != nil {
		return nil, fmt.Errorf("launch: %w", err)
	}

	err = guest.Health(ctx)
	// A cancelled health check also reports a stopped guest.
	if errors.Is(err, workload.ErrStopped) && ctx.Err() == nil {
		return guest, final(err)
	}

	if err == nil {
		err = a.move(ctx, item, workload.Idle)
	}

	return guest, errors.Join(err)
}

// withdraw ends the guest of a failed boot if the workload is ending or has ended.
// Temporal can give up on an attempt whose code runs on, and DestroyWorkload may
// have looked for a guest before that attempt launched one. In any other state, the
// next attempt adopts the guest, or DestroyWorkload ends it. A check before the
// launch wouldn't do, because the cleanup can still come between the two.
func (a ResourceWorkloads) withdraw(ctx context.Context, item workload.Workload, guest port.Guest) {
	err := a.endLate(ctx, item, guest)
	if err != nil {
		// Not faults.Call: it needs a time limit, and the provider's stop doesn't keep one from its caller.
		faults.LogReporter{Log: slog.Default()}.Report(ctx, faults.Report{
			Fault:     faults.CreateFinishesLate,
			Subject:   item.ID,
			State:     faults.Unresolved,
			Since:     time.Now(),
			Tries:     1,
			LastError: err.Error(),
			Source:    "workload.withdraw",
		})
	}
}

// endLate reads the workload, and ends the guest if the workload is ending or has ended.
func (a ResourceWorkloads) endLate(
	ctx context.Context,
	item workload.Workload,
	guest port.Guest,
) error {
	record, err := a.Store.ReadWorkload(ctx, item.ID)
	if err != nil {
		return fmt.Errorf("read the workload: %w", err)
	}

	ending := []workload.State{
		workload.WorkloadTerminating, workload.WorkloadTerminated, workload.Lost,
	}
	if !slices.Contains(ending, record.Workload.State) {
		return nil
	}

	if guest != nil {
		err = guest.Kill(ctx)
	} else {
		err = a.Provider.Discard(ctx, item.Spec)
	}

	if err != nil {
		return fmt.Errorf("end the virtual machine: %w", err)
	}

	return nil
}

// final marks a failure that another attempt can't fix.
func final(cause error) error {
	//nolint:wrapcheck // Preserve Temporal failure type.
	return temporal.NewNonRetryableApplicationError("workload boot failed", "boot-failed", cause)
}

func createHeartbeat(ctx context.Context) {
	for ; activity.IsActivity(ctx) && ctx.Err() == nil; time.Sleep(5 * time.Second) { //nolint:mnd // Beats in time.
		activity.RecordHeartbeat(ctx)
	}
}
