// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// OpenStarts returns the reserved and claimed starts of a locked worker, in the
// order of their workloads' IDs. None of them changes its state while the worker
// is locked.
func (s *Store) OpenStarts(ctx context.Context, workerID string) ([]domain.StartRecord, error) {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return nil, err
	}

	return s.listStarts(ctx, `WHERE s.worker_id=$1 AND s.state IN ('reserved','claimed')
		ORDER BY s.workload_id`, key)
}
