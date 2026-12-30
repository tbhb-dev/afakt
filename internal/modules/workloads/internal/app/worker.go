// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Directory answers what people ask about workers, on the server that holds the
// database lock.
type Directory struct {
	registry WorkerStore
	version  string // The server's own.
	reports  *ReportService
}

// NewDirectory reads, changes and removes the workers of d.Store for a server with this
// version, whose reports go to reports.
func NewDirectory(d Deps, version string, reports *ReportService) *Directory {
	return &Directory{registry: d.Store, version: version, reports: reports}
}

// Worker is a record and whether the worker is ready now.
type Worker struct {
	workloads.WorkerRecord

	Ready workloads.Condition // No column has it. Each read works it out.
	// Held is what the server has on the worker. Only [Directory.Get] reads it.
	Held workloads.Held
}

// List returns the workers by name.
func (d *Directory) List(ctx context.Context) ([]Worker, error) {
	records, err := d.registry.ListWorkers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list workers: %w", err)
	}

	// Here and not in the query, because the databases order text differently.
	slices.SortFunc(
		records,
		func(a, b workloads.WorkerRecord) int { return cmp.Compare(a.Name, b.Name) },
	)

	now := time.Now()
	found := make([]Worker, 0, len(records))

	for _, record := range records {
		found = append(found, Worker{
			WorkerRecord: record,
			Ready:        record.ConditionAt(now, d.version),
			Held:         workloads.Held{Workloads: nil, Total: 0},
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
		WorkerRecord: record, Ready: record.ConditionAt(time.Now(), d.version), Held: held,
	}, nil
}
