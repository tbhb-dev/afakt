// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Registry holds the workers that nobody has removed.
type Registry interface {
	ListWorkers(ctx context.Context) ([]worker.Record, error)
	// ReadWorker takes a name or an ID, and fails with worker.ErrNotFound.
	ReadWorker(ctx context.Context, ref string) (worker.Record, error)
	// RemoveWorker fails with worker.ErrStale unless the worker with this ID is at
	// this revision and not removed.
	// While the worker has workloads, it fails with a [worker.HasWorkloadsError],
	// unless force marks them as lost, which it returns.
	RemoveWorker(ctx context.Context, id string, revision uint64, force bool) (worker.Held, error)
	// HeldWorkloads returns what the server has on the worker with this ID.
	HeldWorkloads(ctx context.Context, id string) (worker.Held, error)
}

// Directory answers what people ask about workers, on the server that holds the
// database lock.
type Directory struct {
	registry Registry
	version  string // The server's own.
	reports  *Service
}

// NewDirectory reads and removes the workers of registry for a server with this
// version, whose reports go to reports.
func NewDirectory(registry Registry, version string, reports *Service) *Directory {
	return &Directory{registry: registry, version: version, reports: reports}
}

// Worker is a record and whether the worker is ready now.
type Worker struct {
	worker.Record

	Ready worker.Condition // No column has it. Each read works it out.
	// Held is what the server has on the worker. Only [Directory.Get] reads it.
	Held worker.Held
}

// List returns the workers by name.
func (d *Directory) List(ctx context.Context) ([]Worker, error) {
	records, err := d.registry.ListWorkers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list workers: %w", err)
	}

	// Here and not in the query, because the databases order text differently.
	slices.SortFunc(records, func(a, b worker.Record) int { return cmp.Compare(a.Name, b.Name) })

	now := time.Now()
	found := make([]Worker, 0, len(records))

	for _, record := range records {
		found = append(found, Worker{
			Record: record, Ready: record.ConditionAt(now, d.version), Held: worker.Held{},
		})
	}

	return found, nil
}

// Get returns the worker with this name or ID.
func (d *Directory) Get(ctx context.Context, ref string) (Worker, error) {
	record, err := d.registry.ReadWorker(ctx, ref)
	if err != nil {
		return Worker{}, fmt.Errorf("get worker: %w", err)
	}

	held, err := d.registry.HeldWorkloads(ctx, record.ID)
	if err != nil {
		return Worker{}, fmt.Errorf("get worker: %w", err)
	}

	return Worker{
		Record: record, Ready: record.ConditionAt(time.Now(), d.version), Held: held,
	}, nil
}

// Remove removes the worker that ref names, if it still has this ID and revision, and
// ends its open report. It fails with worker.ErrStale if it changed or ref now means
// another worker, and with worker.ErrNotFound if ref means none. While the worker has
// workloads, it needs force, which marks them as lost.
func (d *Directory) Remove(
	ctx context.Context, ref, identifier string, revision uint64, force bool,
) (worker.Removal, error) {
	var lost worker.Held

	current, err := d.registry.ReadWorker(ctx, ref)
	if err == nil && (current.ID != identifier || current.Revision != revision) {
		err = worker.ErrStale
	}

	if err == nil {
		lost, err = d.remove(ctx, identifier, revision, force)
	}

	if err != nil {
		return worker.Removal{}, fmt.Errorf("remove worker: %w", err)
	}

	d.reports.remove(identifier) // After the row, so that a later report finds it removed.

	return worker.Removal{ID: identifier, Name: current.Name, Lost: lost}, nil
}

func (d *Directory) remove(
	ctx context.Context, identifier string, revision uint64, force bool,
) (worker.Held, error) {
	lost, err := d.registry.RemoveWorker(ctx, identifier, revision, force)
	if !errors.Is(err, worker.ErrStale) {
		return lost, errors.Join(err)
	}

	// Somebody else can have removed it since the read.
	_, gone := d.registry.ReadWorker(ctx, identifier)
	if errors.Is(gone, worker.ErrNotFound) {
		return lost, errors.Join(gone)
	}

	return lost, errors.Join(err)
}
