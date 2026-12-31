// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// ListAttended returns every instance with an attending client that hasn't ended
// and has no stop, in the order of their workloads' IDs.
func (s *Store) ListAttended(ctx context.Context) ([]domain.InstanceRecord, error) {
	return s.listInstances(ctx, `WHERE s.is_attended AND s.state<>'ended'
		AND s.stop_requested_at IS NULL ORDER BY s.workload_id`)
}
