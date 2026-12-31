// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// The columns that a report writes, and the values that follow a worker's ID and
// name in their order.
const (
	reportFields = `os,architecture,hypervisor,version,capacity_cpus,capacity_memory_bytes,
		capacity_workloads,allocatable_cpus,allocatable_memory_bytes,allocatable_workloads,
		overhead_memory_bytes,worker_not_ready_reason,report_run,report_sequence,reported_at,
		updated_at,isolation_level`
	reportValues = "$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$17,$18"
)

// LockOrRegisterWorker locks the row of the report's worker. Without one, it
// writes one from the report, and registered is true. It fails with
// [workloads.ErrNameInUse].
func (s *Store) LockOrRegisterWorker(
	ctx context.Context, report workloads.Report,
) (domain.WorkerRow, bool, error) {
	row, err := s.LockWorker(ctx, report.ID)
	if !errors.Is(err, workloads.ErrWorkerNotFound) {
		return row, false, err
	}

	args, err := s.reportArgs(report, time.Now())
	if err != nil {
		return row, false, err
	}

	// Without a target, it also takes a repeated name, and a second server that
	// registers the same worker makes this one wait, and then write nothing.
	const insert = "INSERT INTO workers (id,name,revision,is_unschedulable,user_labels," +
		reportFields + ") VALUES ($1,$2,1,false,'{}'," + reportValues +
		") ON CONFLICT DO NOTHING RETURNING id"

	registered := true

	err = s.writeOne(ctx, sql.ErrNoRows, insert, args...)
	if errors.Is(err, sql.ErrNoRows) {
		registered = false
	} else if err != nil {
		return row, false, fmt.Errorf("register the worker: %w", err)
	}

	row, err = s.LockWorker(ctx, report.ID)
	// Another worker has the name.
	if errors.Is(err, workloads.ErrWorkerNotFound) {
		return row, false, workloads.ErrNameInUse
	}

	return row, registered, err
}

// SaveWorker writes a newer report on a locked worker. It fails with
// [workloads.ErrNameInUse].
func (s *Store) SaveWorker(ctx context.Context, report workloads.Report) error {
	args, err := s.reportArgs(report, time.Now())
	if err != nil {
		return err
	}

	const refresh = "UPDATE workers SET (name," + reportFields + ") = ($2," + reportValues +
		") WHERE id=$1 RETURNING id"

	err = s.writeOne(ctx, workloads.ErrWorkerNotFound, refresh, args...)
	if _, repeated := s.db.UniqueViolation(err); repeated {
		return workloads.ErrNameInUse
	}

	return err
}

func (s *Store) reportArgs(report workloads.Report, reportedAt time.Time) ([]any, error) {
	key, err := s.db.ID("worker", report.ID)
	if err != nil {
		return nil, err
	}

	all, free := report.Capacity, report.Allocatable

	return []any{
		key, report.Name, report.OS, report.Architecture, report.Hypervisor, report.Version,
		all.CPUs, all.MemoryBytes, all.Workloads, free.CPUs, free.MemoryBytes, free.Workloads,
		report.OverheadMemoryBytes, report.NotReadyReason, report.Run, report.Sequence,
		s.db.TimeValue(reportedAt), report.IsolationLevel,
	}, nil
}

// LockWorker locks a worker's row, also one of a removed worker. It fails with
// [workloads.ErrWorkerNotFound] without a row.
func (s *Store) LockWorker(ctx context.Context, workerID string) (domain.WorkerRow, error) {
	return s.workerRow(ctx, workerID, s.db.ForUpdate())
}

// ReadWorkerRow reads a worker without a lock. A worker without a row reads as
// removed.
func (s *Store) ReadWorkerRow(ctx context.Context, workerID string) (domain.WorkerRow, error) {
	row, err := s.workerRow(ctx, workerID, "")
	if errors.Is(err, workloads.ErrWorkerNotFound) {
		return noWorker(workerID), nil
	}

	return row, err
}

func noWorker(workerID string) domain.WorkerRow {
	return domain.WorkerRow{
		ID: workerID, Name: "", Run: 0, Sequence: 0, Control: 0, Removed: true,
		ReportedAt: time.Time{},
	}
}

func (s *Store) workerRow(
	ctx context.Context, workerID, lock string,
) (domain.WorkerRow, error) {
	var none domain.WorkerRow

	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return none, err
	}

	var row workerRowScan

	err = s.scan(ctx, row.targets(),
		"SELECT "+workerRowColumns+" FROM workers k WHERE k.id=$1"+lock, key)
	if errors.Is(err, sql.ErrNoRows) {
		return none, workloads.ErrWorkerNotFound
	}

	if err != nil {
		return none, fmt.Errorf("read worker: %w", err)
	}

	return row.row(workerID), nil
}

// workerRowColumns are what a change of an instance reads of its worker.
const workerRowColumns = `k.name, k.report_run, k.report_sequence, k.control_no, k.removed_at,
	k.reported_at`

// workerRowScan reads workerRowColumns. All of it is NULL where a join found no
// worker.
type workerRowScan struct {
	name                   sql.NullString
	run, sequence, control sql.NullInt64
	removed, reported      database.Time
}

func (r *workerRowScan) targets() []any {
	return []any{&r.name, &r.run, &r.sequence, &r.control, &r.removed, &r.reported}
}

// row returns the worker with this ID. A worker without a row reads as removed.
func (r *workerRowScan) row(workerID string) domain.WorkerRow {
	if !r.name.Valid {
		return noWorker(workerID)
	}

	return domain.WorkerRow{
		ID: workerID, Name: r.name.String, Run: r.run.Int64, Sequence: r.sequence.Int64,
		Control: r.control.Int64, Removed: !r.removed.IsZero(), ReportedAt: r.reported.Time,
	}
}
