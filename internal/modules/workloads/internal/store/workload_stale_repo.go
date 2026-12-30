// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// ReservedStarts returns every reserved start, without a lock, in the order of
// their workloads' IDs.
func (s *Store) ReservedStarts(ctx context.Context) ([]domain.StartRecord, error) {
	return s.listStarts(ctx, "WHERE s.state='reserved' ORDER BY s.workload_id")
}

// MarkNotPolling marks a locked worker as taking no work since a time.
func (s *Store) MarkNotPolling(ctx context.Context, workerID string, since time.Time) error {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, "UPDATE workers SET not_polling_since=$2 WHERE id=$1",
		key, s.db.TimeValue(since))
	if err != nil {
		return fmt.Errorf("mark the worker that takes no work: %w", err)
	}

	return nil
}
