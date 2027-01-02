// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// The rows of removed workers stay, and no read returns them.
const (
	// workerColumns are what scanWorker reads.
	workerColumns = `id,name,revision,is_unschedulable,user_labels,os,architecture,
	hypervisor,version,capacity_cpus,capacity_memory_bytes,capacity_workloads,allocatable_cpus,
	allocatable_memory_bytes,allocatable_workloads,overhead_memory_bytes,worker_not_ready_reason,
	reported_at,not_polling_since`
	workerQuery = "SELECT " + workerColumns + " FROM workers WHERE removed_at IS NULL"
)

// ListWorkers returns the workers that nobody has removed, in no particular order.
func (s Store) ListWorkers(ctx context.Context) ([]worker.Record, error) {
	rows, err := s.database.DB.QueryContext(ctx, workerQuery)
	if err != nil {
		return nil, fmt.Errorf("list workers: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var found []worker.Record

	for rows.Next() {
		record, err := s.scanWorker(rows)
		if err != nil {
			return nil, err
		}

		found = append(found, record)
	}

	return found, errors.Join(rows.Err())
}

// ReadWorker returns the worker with this name or ID, unless somebody removed it.
func (s Store) ReadWorker(ctx context.Context, ref string) (worker.Record, error) {
	// A name has no underscore and starts with a letter, so it's never an ID.
	query, value := workerQuery+" AND name=$1", ref

	key, err := s.database.ID("worker", ref)
	if err == nil {
		query, value = workerQuery+" AND id=$1", key
	}

	record, err := s.scanWorker(s.database.DB.QueryRowContext(ctx, query, value))
	if errors.Is(err, sql.ErrNoRows) {
		return worker.Record{}, worker.ErrNotFound
	}

	return record, err
}

func (s Store) scanWorker(row interface{ Scan(dest ...any) error }) (worker.Record, error) {
	var (
		record   worker.Record
		key      string
		labels   []byte
		reported dialect.Time
		silent   dialect.Time
	)

	all, free := &record.Capacity, &record.Allocatable

	err := row.Scan(&key, &record.Name, &record.Revision, &record.Unschedulable, &labels,
		&record.OS, &record.Architecture, &record.Hypervisor, &record.Version,
		&all.CPUs, &all.MemoryBytes, &all.Workloads, &free.CPUs, &free.MemoryBytes, &free.Workloads,
		&record.OverheadMemoryBytes, &record.NotReadyReason, &reported, &silent)
	if err != nil {
		return record, fmt.Errorf("read worker: %w", err)
	}

	record.ReportedAt, record.NotPollingSince = reported.Time, silent.Time
	record.ID, err = s.database.PublicID("worker", key)

	return record, errors.Join(err, json.Unmarshal(labels, &record.UserLabels))
}
