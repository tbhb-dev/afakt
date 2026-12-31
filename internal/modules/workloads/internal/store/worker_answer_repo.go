// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// OpenInstances returns the reserved and claimed instances of a locked worker, in the
// order of their workloads' IDs. None of them changes its state while the worker
// is locked.
func (s *Store) OpenInstances(
	ctx context.Context,
	workerID string,
) ([]domain.InstanceRecord, error) {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return nil, err
	}

	return s.listInstances(ctx, `WHERE s.worker_id=$1 AND s.state IN ('reserved','claimed')
		ORDER BY s.workload_id`, key)
}
