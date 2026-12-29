// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"cmp"
	"context"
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
	RemoveWorker(ctx context.Context, id string, revision uint64) error
	// SetWorkerLabels writes the labels of people, under the same condition, and
	// raises the revision.
	SetWorkerLabels(
		ctx context.Context, id string, revision uint64, labels map[string]string,
	) (worker.Record, error)
	// SetWorkerUnschedulable does the same for the mark that closes a worker.
	SetWorkerUnschedulable(
		ctx context.Context, id string, revision uint64, unschedulable bool,
	) (worker.Record, error)
}

// Directory answers what people ask about workers, on the server that holds the
// database lock.
type Directory struct {
	registry Registry
	version  string // The server's own.
	reports  *Service
}

// NewDirectory reads, changes and removes the workers of registry for a server with this
// version, whose reports go to reports.
func NewDirectory(registry Registry, version string, reports *Service) *Directory {
	return &Directory{registry: registry, version: version, reports: reports}
}

// Worker is a record and whether the worker is ready now.
type Worker struct {
	worker.Record

	Ready worker.Condition // No column has it. Each read works it out.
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
		found = append(found, Worker{record, record.ConditionAt(now, d.version)})
	}

	return found, nil
}

// Get returns the worker with this name or ID.
func (d *Directory) Get(ctx context.Context, ref string) (Worker, error) {
	record, err := d.registry.ReadWorker(ctx, ref)
	if err != nil {
		return Worker{}, fmt.Errorf("get worker: %w", err)
	}

	return Worker{record, record.ConditionAt(time.Now(), d.version)}, nil
}

// Remove removes the worker that ref names, if it still has this ID and revision, and
// ends its open report. It fails with worker.ErrStale if it changed or ref now means
// another worker, and with worker.ErrNotFound if ref means none.
func (d *Directory) Remove(ctx context.Context, ref, identifier string, revision uint64) error {
	_, err := d.seen(ctx, ref, identifier, revision)
	if err == nil {
		err = d.orGone(ctx, identifier, d.registry.RemoveWorker(ctx, identifier, revision))
	}

	if err != nil {
		return fmt.Errorf("remove worker: %w", err)
	}

	d.reports.remove(identifier) // After the row, so that a later report finds it removed.

	return nil
}
