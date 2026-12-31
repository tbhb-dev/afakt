// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const selectWorkloadPage = `WITH page AS (
		SELECT id, spec, phase, reason, created_at FROM workloads
		WHERE project_id=$1 AND (id < $3 OR $3 IS NULL)
		ORDER BY id DESC LIMIT $2
	)
	SELECT page.id, page.spec, page.phase, page.reason, page.created_at, tally.total
	FROM (SELECT COUNT(*) AS total FROM workloads WHERE project_id=$1) AS tally
	LEFT JOIN page ON true ORDER BY page.id DESC`

// ListWorkloadRecords reads the page and its total in the same database snapshot.
// IDs contain the creation time and give the two dialects the same ordering.
func (s *Store) ListWorkloadRecords(
	ctx context.Context, project, after string, limit int,
) ([]workloads.WorkloadRecord, int, error) {
	projectKey, projectErr := s.db.ID("project", project)
	afterKey, afterErr := s.db.OptionalID("workload", after)

	if projectErr != nil || afterErr != nil {
		return nil, 0, fmt.Errorf(
			"convert workload list IDs: %w",
			errors.Join(projectErr, afterErr),
		)
	}

	var (
		found []workloads.WorkloadRecord
		total int
	)

	err := s.each(ctx, func(rows *sql.Rows) error {
		var (
			key, spec, phase, reason sql.NullString
			created                  database.Time
		)

		err := rows.Scan(&key, &spec, &phase, &reason, &created, &total)
		if err != nil {
			return fmt.Errorf("scan workload list row: %w", err)
		}

		if !key.Valid {
			return nil // The total is available even if the page is empty.
		}

		workloadID, err := s.db.PublicID("workload", key.String)
		if err != nil {
			return fmt.Errorf("read workload ID: %w", err)
		}

		var record workloads.WorkloadRecord

		record.ID, record.ProjectID = workloadID, project
		record.Spec, record.CreatedAt = workloads.StoredSpec(spec.String), created.Time
		record.Phase, record.Reason = workloads.WorkloadPhase(phase.String), reason.String
		found = append(found, record)

		return nil
	}, selectWorkloadPage, projectKey, limit, afterKey)
	if err != nil {
		return nil, 0, fmt.Errorf("read workload list: %w", err)
	}

	return found, total, nil
}
