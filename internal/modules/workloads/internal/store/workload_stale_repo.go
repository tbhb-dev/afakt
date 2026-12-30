// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// ReservedStarts returns every reserved start, without a lock, in the order of
// their workloads' IDs.
func (s *Store) ReservedStarts(ctx context.Context) ([]domain.StartRecord, error) {
	return s.listStarts(ctx, "WHERE s.state='reserved' ORDER BY s.workload_id")
}
