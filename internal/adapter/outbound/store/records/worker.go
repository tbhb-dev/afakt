// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// SaveWorkerReport keeps the newest report of a live worker, including its name,
// and what it says about the worker's starts. It fails with worker.ErrRemoved for a
// removed worker.
func (s Store) SaveWorkerReport(ctx context.Context, report worker.Report) error {
	key, err := s.database.ID("worker", report.ID)
	if err != nil {
		return err
	}

	transaction, err := s.database.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin worker report: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	err = s.writeReport(ctx, transaction, key, report)
	if err != nil {
		if s.workerConflict(err) == "workers_name_key" {
			return worker.ErrNameInUse
		}

		return err
	}

	return errors.Join(transaction.Commit())
}

func (s Store) writeReport(
	ctx context.Context, transaction *sql.Tx, key string, report worker.Report,
) error {
	const fields = `os,architecture,hypervisor,version,capacity_cpus,capacity_memory_bytes,
		capacity_workloads,allocatable_cpus,allocatable_memory_bytes,allocatable_workloads,
		overhead_memory_bytes,worker_not_ready_reason,report_run,report_sequence,reported_at,updated_at`

	const values = "$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$17"

	const insert = `INSERT INTO workers (id,name,revision,is_unschedulable,user_labels,` + fields + `)
		VALUES ($1,$2,1,false,'{}',` + values + `) RETURNING id`

	const refresh = `UPDATE workers SET (name,` + fields + `) = ($2,` + values + `)
		WHERE id=$1 RETURNING id`

	last, err := s.lockWorker(ctx, transaction, key)

	all, free := report.Capacity, report.Allocatable
	args := []any{
		key, report.Name, report.OS, report.Architecture, report.Hypervisor, report.Version,
		all.CPUs, all.MemoryBytes, all.Workloads, free.CPUs, free.MemoryBytes, free.Workloads,
		report.OverheadMemoryBytes, report.NotReadyReason, report.Run, report.Sequence,
		s.database.TimeValue(time.Now()),
	}

	if errors.Is(err, sql.ErrNoRows) {
		// A failed insert aborts a PostgreSQL transaction. Keep a savepoint
		// so a second read can lock the row a concurrent insert committed.
		inserted, insertErr := s.registerWorker(ctx, transaction, insert, args)
		if inserted || insertErr != nil {
			return insertErr
		}

		last, err = s.lockWorker(ctx, transaction, key)
	}

	if err != nil {
		return err
	}

	// Before anything else, so that no report brings a removed worker back.
	if last.removed {
		return worker.ErrRemoved
	}

	if !worker.Newer(int64(report.Run), int64(report.Sequence), last.run, last.sequence) {
		return nil
	}

	err = dialect.WriteOne(transaction.QueryRowContext(ctx, refresh, args...), sql.ErrNoRows)
	if err != nil {
		return err
	}

	return s.applyReport(ctx, transaction, key, report)
}

// RemoveWorker keeps the row of a worker and frees its name. It fails with
// worker.ErrStale unless the worker with this ID is at this revision and not removed.
func (s Store) RemoveWorker(ctx context.Context, identifier string, revision uint64) error {
	key, err := s.database.ID("worker", identifier)
	if err != nil {
		return err
	}

	query := "UPDATE workers SET removed_at=" + s.database.Now() + ",updated_at=" + s.database.Now() +
		" WHERE id=$1 AND revision=$2 AND removed_at IS NULL RETURNING id"

	return dialect.WriteOne(
		s.database.DB.QueryRowContext(ctx, query, key, revision),
		worker.ErrStale,
	)
}

type lastReport struct {
	removed       bool
	run, sequence int64
}

func (s Store) lockWorker(
	ctx context.Context, transaction *sql.Tx, key string,
) (lastReport, error) {
	query := "SELECT removed_at IS NOT NULL,report_run,report_sequence FROM workers WHERE id=$1"
	if s.database.Postgres {
		query += " FOR UPDATE"
	}

	var last lastReport

	err := transaction.QueryRowContext(ctx, query, key).
		Scan(&last.removed, &last.run, &last.sequence)
	if err != nil {
		return last, fmt.Errorf("read worker: %w", err)
	}

	return last, nil
}

func (s Store) registerWorker(
	ctx context.Context, transaction *sql.Tx, insert string, args []any,
) (bool, error) {
	if s.database.Postgres {
		_, err := transaction.ExecContext(ctx, "SAVEPOINT registration")
		if err != nil {
			return false, fmt.Errorf("prepare registration: %w", err)
		}
	}

	err := dialect.WriteOne(transaction.QueryRowContext(ctx, insert, args...), sql.ErrNoRows)
	if s.workerConflict(err) != "workers_pkey" {
		return err == nil, err
	}

	_, err = transaction.ExecContext(ctx, "ROLLBACK TO registration")
	if err != nil {
		return false, fmt.Errorf("recover registration: %w", err)
	}

	return false, nil
}
