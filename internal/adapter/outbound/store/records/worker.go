// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// SaveWorkerReport registers a worker or refreshes a live worker with the same ID and name.
func (s Store) SaveWorkerReport(ctx context.Context, report worker.Report) error {
	key, err := s.databaseID("worker", report.ID)
	if err != nil {
		return err
	}

	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin worker report: %w", err)
	}
	defer func() { _ = transaction.Rollback() }()

	// Let either unique index settle a race. On PostgreSQL the next statement
	// sees the winner even if the insert had to wait for its commit.
	const insert = `INSERT INTO workers (id,name,revision,is_unschedulable,user_labels,
		os,architecture,hypervisor,version,capacity_cpus,capacity_memory_bytes,capacity_workloads,
		allocatable_cpus,allocatable_memory_bytes,allocatable_workloads,overhead_memory_bytes,
		worker_not_ready_reason,report_run,report_sequence,reported_at,updated_at)
		VALUES ($1,$2,1,false,'{}',$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$17)
		ON CONFLICT DO NOTHING RETURNING id`

	const refresh = `UPDATE workers SET os=$3,architecture=$4,hypervisor=$5,version=$6,
		capacity_cpus=$7,capacity_memory_bytes=$8,capacity_workloads=$9,
		allocatable_cpus=$10,allocatable_memory_bytes=$11,allocatable_workloads=$12,
		overhead_memory_bytes=$13,worker_not_ready_reason=$14,report_run=$15,report_sequence=$16,
		reported_at=$17,updated_at=$17 WHERE id=$1 AND name=$2 AND removed_at IS NULL RETURNING id`

	all, free := report.Capacity, report.Allocatable
	args := []any{
		key, report.Name, report.OS, report.Architecture, report.Hypervisor, report.Version,
		all.CPUs, all.MemoryBytes, all.Workloads, free.CPUs, free.MemoryBytes, free.Workloads,
		report.OverheadMemoryBytes, report.NotReadyReason, report.Run, report.Sequence,
		s.timeValue(time.Now()),
	}

	err = writeOne(transaction.QueryRowContext(ctx, insert, args...), worker.ErrNameInUse)
	if errors.Is(err, worker.ErrNameInUse) {
		err = writeOne(transaction.QueryRowContext(ctx, refresh, args...), worker.ErrNameInUse)
	}

	if err != nil {
		return err
	}

	return errors.Join(transaction.Commit())
}
