// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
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
func (s *Store) ListWorkers(ctx context.Context) ([]workloads.WorkerRecord, error) {
	var found []workloads.WorkerRecord

	err := s.each(ctx, func(rows *sql.Rows) error {
		var row workerScan

		err := rows.Scan(row.targets()...)
		if err != nil {
			return fmt.Errorf("read worker: %w", err)
		}

		record, err := s.workerRecord(&row)
		found = append(found, record)

		return err
	}, workerQuery)
	if err != nil {
		return nil, fmt.Errorf("list workers: %w", err)
	}

	return found, nil
}

// ReadWorker returns the worker with this name or ID, unless somebody removed it.
func (s *Store) ReadWorker(ctx context.Context, ref string) (workloads.WorkerRecord, error) {
	// A name has no underscore and starts with a letter, so it's never an ID.
	query, value := workerQuery+" AND name=$1", ref

	key, err := s.db.ID("worker", ref)
	if err == nil {
		query, value = workerQuery+" AND id=$1", key
	}

	return s.oneWorker(ctx, workloads.ErrWorkerNotFound, query, value)
}

// oneWorker reads the worker that a statement returns, and fails with none
// without one.
func (s *Store) oneWorker(
	ctx context.Context, none error, query string, args ...any,
) (workloads.WorkerRecord, error) {
	var row workerScan

	err := s.scan(ctx, row.targets(), query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return workloads.WorkerRecord{}, none
	}

	if err != nil {
		return workloads.WorkerRecord{}, fmt.Errorf("read worker: %w", err)
	}

	return s.workerRecord(&row)
}

// workerScan reads workerColumns.
type workerScan struct {
	record           workloads.WorkerRecord
	key              string
	labels           []byte
	reported, silent database.Time
}

func (r *workerScan) targets() []any {
	record := &r.record
	all, free := &record.Capacity, &record.Allocatable

	return []any{
		&r.key, &record.Name, &record.Revision, &record.Unschedulable, &r.labels,
		&record.OS, &record.Architecture, &record.Hypervisor, &record.Version,
		&all.CPUs, &all.MemoryBytes, &all.Workloads, &free.CPUs, &free.MemoryBytes, &free.Workloads,
		&record.OverheadMemoryBytes, &record.NotReadyReason, &r.reported, &r.silent,
	}
}

func (s *Store) workerRecord(row *workerScan) (workloads.WorkerRecord, error) {
	record := row.record
	record.ReportedAt, record.NotPollingSince = row.reported.Time, row.silent.Time

	var err error

	record.ID, err = s.db.PublicID("worker", row.key)

	return record, errors.Join(err, json.Unmarshal(row.labels, &record.UserLabels))
}
