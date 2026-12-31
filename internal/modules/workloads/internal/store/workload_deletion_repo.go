// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Deletions returns the oldest deletions that the worker has yet to confirm, in
// the order of their numbers, at most [workloads.MaxDeletions].
func (s *Store) Deletions(ctx context.Context, workerID string) ([]workloads.Deletion, error) {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return nil, err
	}

	var found []workloads.Deletion

	err = s.each(ctx, func(rows *sql.Rows) error {
		var (
			workload string
			deletion workloads.Deletion
		)

		err := rows.Scan(&workload, &deletion.Number)
		if err != nil {
			return fmt.Errorf("read a deletion: %w", err)
		}

		deletion.WorkloadID, err = s.db.PublicID("workload", workload)
		found = append(found, deletion)

		return err
	}, `SELECT id, deletion_control_no FROM workloads WHERE deletion_worker_id=$1
		ORDER BY deletion_control_no LIMIT $2`, key, workloads.MaxDeletions)
	if err != nil {
		return nil, fmt.Errorf("list the worker's deletions: %w", err)
	}

	return found, nil
}
