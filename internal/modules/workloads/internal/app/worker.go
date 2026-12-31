// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Directory answers what people ask about workers, on the server that holds the
// database lock.
type Directory struct {
	registry WorkerStore
	version  string // The server's own.
	reports  *ReportService
	audit    audit.Logger
	actor    string // Who asks for a change, or empty. See As.
}

// NewDirectory reads, changes and removes the workers of d.Store for a server with this
// version, whose reports go to reports.
func NewDirectory(d Deps, version string, reports *ReportService) *Directory {
	return &Directory{
		registry: d.Store, version: version, reports: reports, audit: d.Audit, actor: "",
	}
}

// As returns the directory for one caller, whom the records of its changes name.
func (d *Directory) As(actor string) *Directory {
	named := *d
	named.actor = actor

	return &named
}

// List returns the workers by name.
func (d *Directory) List(ctx context.Context) ([]workloads.Worker, error) {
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
	found := make([]workloads.Worker, 0, len(records))

	for _, record := range records {
		found = append(found, workloads.Worker{
			WorkerRecord: record,
			Ready:        record.ConditionAt(now, d.version),
			Held:         workloads.Held{Workloads: nil, Total: 0},
		})
	}

	return found, nil
}

// Get returns the worker with this name or ID.
func (d *Directory) Get(ctx context.Context, ref string) (workloads.Worker, error) {
	record, err := d.registry.ReadWorker(ctx, ref)
	if err != nil {
		return workloads.Worker{}, fmt.Errorf("get worker: %w", err)
	}

	held, err := d.registry.HeldWorkloads(ctx, record.ID)
	if err != nil {
		return workloads.Worker{}, fmt.Errorf("get worker: %w", err)
	}

	return workloads.Worker{
		WorkerRecord: record, Ready: record.ConditionAt(time.Now(), d.version), Held: held,
	}, nil
}
