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
}

// Directory answers what people ask about workers, on the server that holds the
// database lock.
type Directory struct {
	registry Registry
	version  string // The server's own.
}

// NewDirectory reads the workers of registry for a server with this version.
func NewDirectory(registry Registry, version string) *Directory {
	return &Directory{registry: registry, version: version}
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
