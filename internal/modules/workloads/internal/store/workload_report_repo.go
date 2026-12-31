// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// SaveProgress writes what the worker's reports say of a locked reserved instance.
// It leaves the instance's revision alone.
func (s *Store) SaveProgress(ctx context.Context, instance domain.InstanceRecord) error {
	key, err := s.db.ID("workload_instance", instance.ID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `UPDATE workload_instances SET listed_no=$2, progress=$3, progressed_at=$4
		WHERE id=$1`, key, positive(instance.ListedReservation), instance.Progress,
		s.db.TimeValue(instance.ProgressedAt))
	if err != nil {
		return fmt.Errorf("record the progress of a preparation: %w", err)
	}

	return nil
}

// LockWorkload holds a workload's row. It doesn't keep anyone from referring to
// the workload.
func (s *Store) LockWorkload(
	ctx context.Context, workloadID string,
) (workloads.WorkloadRecord, error) {
	var none workloads.WorkloadRecord

	key, err := s.db.ID("workload", workloadID)
	if err != nil {
		return none, err
	}

	lock := ""
	if s.db.ForUpdate() != "" {
		lock = " FOR NO KEY UPDATE"
	}

	var row workloadRow

	err = s.scan(ctx, row.targets(), selectWorkloads+" WHERE id=$1"+lock, key)
	if errors.Is(err, sql.ErrNoRows) {
		return none, workloads.ErrWorkloadNotFound
	}

	if err != nil {
		return none, fmt.Errorf("lock workload: %w", err)
	}

	return s.workloadRecord(&row)
}
