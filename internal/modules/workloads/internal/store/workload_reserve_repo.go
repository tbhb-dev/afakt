// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// OldestWaitingInstance finds an eligible instance and its workload without locking
// them. The caller checks both again after acquiring their locks.
func (s *Store) OldestWaitingInstance(
	ctx context.Context, workerID string, now time.Time,
) (string, string, error) {
	worker, err := s.db.ID("worker", workerID)
	if err != nil {
		return "", "", err
	}

	var key, parent string

	err = s.scan(ctx, []any{&key, &parent}, `SELECT s.id, s.workload_id
		FROM workload_instances s JOIN workloads w ON w.id=s.workload_id
		WHERE (w.worker_id IS NULL OR w.worker_id=$1)
		  AND (s.state='waiting' OR (s.state='withdrawn' AND (s.retry_after IS NULL OR s.retry_after<=$2)))
		  AND s.stop_requested_at IS NULL AND w.termination_requested_at IS NULL
		  AND w.state NOT IN ('terminating','terminated','lost','quarantined')
		ORDER BY s.queued_at, s.id LIMIT 1`, worker, s.db.TimeValue(now))
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil
	}

	if err != nil {
		return "", "", err
	}

	instanceID, instanceErr := s.db.PublicID("workload_instance", key)
	workloadID, workloadErr := s.db.PublicID("workload", parent)

	return instanceID, workloadID, errors.Join(instanceErr, workloadErr)
}
