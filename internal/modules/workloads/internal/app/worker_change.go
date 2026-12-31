// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Label changes the labels that people set on the worker that ref names, if it still has
// this ID and revision, and returns it as it is then. It applies all changes or none,
// and keeps the revision if the labels stay as they were. It fails like Remove, or with
// an error of [domain.ChangeLabels].
func (d *Directory) Label(
	ctx context.Context, ref, identifier string, revision uint64, changes []workloads.LabelChange,
) (workloads.Worker, error) {
	current, err := d.seen(ctx, ref, identifier, revision)

	var labels map[string]string
	if err == nil {
		labels, err = domain.ChangeLabels(current.UserLabels, changes)
	}

	if err == nil && !maps.Equal(labels, current.UserLabels) {
		current, err = d.registry.SetWorkerLabels(ctx, identifier, revision, labels)
		err = d.orGone(ctx, identifier, err)
	}

	if err != nil {
		return workloads.Worker{}, fmt.Errorf("label worker: %w", err)
	}

	return workloads.Worker{
		WorkerRecord: current,
		Ready:        current.ConditionAt(time.Now(), d.version),
		Held:         workloads.Held{Workloads: nil, Total: 0},
	}, nil
}

// Cordon closes the worker that ref names to new workloads, or opens it, if it still has
// this ID and revision, and returns it as it is then. What runs there, and whether the
// worker is ready, stay as they are. Asking for the state that it has keeps the
// revision. It fails like Remove.
func (d *Directory) Cordon(
	ctx context.Context, ref, identifier string, revision uint64, unschedulable bool,
) (workloads.Worker, error) {
	current, err := d.seen(ctx, ref, identifier, revision)
	if err == nil && current.Unschedulable != unschedulable {
		current, err = d.registry.SetWorkerUnschedulable(ctx, identifier, revision, unschedulable)
		err = d.orGone(ctx, identifier, err)
	}

	if err != nil {
		return workloads.Worker{}, fmt.Errorf("cordon worker: %w", err)
	}

	return workloads.Worker{
		WorkerRecord: current,
		Ready:        current.ConditionAt(time.Now(), d.version),
		Held:         workloads.Held{Workloads: nil, Total: 0},
	}, nil
}

// seen returns the worker that ref names, if it has this ID and revision. It fails with
// workloads.ErrStale if it changed or ref now means another worker, and with
// workloads.ErrWorkerNotFound if ref means none.
func (d *Directory) seen(
	ctx context.Context, ref, identifier string, revision uint64,
) (workloads.WorkerRecord, error) {
	current, err := d.registry.ReadWorker(ctx, ref)
	if err == nil && (current.ID != identifier || current.Revision != revision) {
		err = workloads.ErrStale
	}

	return current, errors.Join(err)
}

// orGone returns the error of a write that found no worker at the revision. Somebody
// else can have removed it since the read, and then it's workloads.ErrWorkerNotFound.
func (d *Directory) orGone(ctx context.Context, identifier string, err error) error {
	if !errors.Is(err, workloads.ErrStale) {
		return errors.Join(err)
	}

	_, gone := d.registry.ReadWorker(ctx, identifier)
	if errors.Is(gone, workloads.ErrWorkerNotFound) {
		return errors.Join(gone)
	}

	return errors.Join(err)
}
