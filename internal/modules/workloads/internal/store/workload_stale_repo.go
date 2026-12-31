// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// ReservedInstances returns every reserved instance, without a lock, in the order of
// their workloads' IDs.
func (s *Store) ReservedInstances(ctx context.Context) ([]domain.InstanceRecord, error) {
	return s.listInstances(ctx, "WHERE s.state='reserved' ORDER BY s.workload_id")
}
