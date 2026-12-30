// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Label changes the labels that people set on the worker that ref names, if it still has
// this ID and revision, and returns it as it is then. It applies all changes or none,
// and keeps the revision if the labels stay as they were. It fails like Remove, or with
// an error of [worker.ChangeLabels].
func (d *Directory) Label(
	ctx context.Context, ref, identifier string, revision uint64, changes []worker.LabelChange,
) (Worker, error) {
	current, err := d.seen(ctx, ref, identifier, revision)

	var labels map[string]string
	if err == nil {
		labels, err = worker.ChangeLabels(current.UserLabels, changes)
	}

	if err == nil && !maps.Equal(labels, current.UserLabels) {
		current, err = d.registry.SetWorkerLabels(ctx, identifier, revision, labels)
		err = d.orGone(ctx, identifier, err)
	}

	if err != nil {
		return Worker{}, fmt.Errorf("label worker: %w", err)
	}

	return Worker{
		Record: current,
		Ready:  current.ConditionAt(time.Now(), d.version),
		Held:   worker.Held{Workloads: nil, Total: 0},
	}, nil
}

// Cordon closes the worker that ref names to new workloads, or opens it, if it still has
// this ID and revision, and returns it as it is then. What runs there, and whether the
// worker is ready, stay as they are. Asking for the state that it has keeps the
// revision. It fails like Remove.
func (d *Directory) Cordon(
	ctx context.Context, ref, identifier string, revision uint64, unschedulable bool,
) (Worker, error) {
	current, err := d.seen(ctx, ref, identifier, revision)
	if err == nil && current.Unschedulable != unschedulable {
		current, err = d.registry.SetWorkerUnschedulable(ctx, identifier, revision, unschedulable)
		err = d.orGone(ctx, identifier, err)
	}

	if err != nil {
		return Worker{}, fmt.Errorf("cordon worker: %w", err)
	}

	return Worker{
		Record: current,
		Ready:  current.ConditionAt(time.Now(), d.version),
		Held:   worker.Held{Workloads: nil, Total: 0},
	}, nil
}

// seen returns the worker that ref names, if it has this ID and revision. It fails with
// worker.ErrStale if it changed or ref now means another worker, and with
// worker.ErrNotFound if ref means none.
func (d *Directory) seen(
	ctx context.Context, ref, identifier string, revision uint64,
) (worker.Record, error) {
	current, err := d.registry.ReadWorker(ctx, ref)
	if err == nil && (current.ID != identifier || current.Revision != revision) {
		err = worker.ErrStale
	}

	return current, errors.Join(err)
}

// orGone returns the error of a write that found no worker at the revision. Somebody
// else can have removed it since the read, and then it's worker.ErrNotFound.
func (d *Directory) orGone(ctx context.Context, identifier string, err error) error {
	if !errors.Is(err, worker.ErrStale) {
		return errors.Join(err)
	}

	_, gone := d.registry.ReadWorker(ctx, identifier)
	if errors.Is(gone, worker.ErrNotFound) {
		return errors.Join(gone)
	}

	return errors.Join(err)
}
