// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Start reads one start, including an ended one, within its workload and project.
func (s workloadReader) Start(
	ctx context.Context, projectID, workloadID, id string,
) (workload.Start, error) {
	project, projectErr := s.databaseID("project", projectID)
	parent, parentErr := s.databaseID("workload", workloadID)
	key, keyErr := s.databaseID("workload_start", id)

	err := errors.Join(projectErr, parentErr, keyErr)
	if err != nil {
		return workload.Start{}, err
	}

	const query = `SELECT request_key, request_digest, created_at, queued_at, command,
		active_deadline, is_exclusive, exclusive_text, state, revision, ` + startStatusColumns + `
		FROM workload_starts WHERE project_id=$1 AND workload_id=$2 AND id=$3`

	var (
		start        workload.Start
		created, age storedTime
		deadline     sql.NullInt64
		status       startStatus
	)

	err = s.db.QueryRowContext(ctx, query, project, parent, key).Scan(append([]any{
		&start.RequestKey, &start.RequestDigest, &created, &age, &start.Command,
		&deadline, &start.Exclusive, &start.ExclusiveText, &start.State, &start.Revision,
	}, status.targets()...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return workload.Start{}, workload.ErrNotFound
	}

	if err != nil {
		return workload.Start{}, fmt.Errorf("read workload start: %w", err)
	}

	start.ID, keyErr = s.publicID("workload_start", key)
	start.WorkloadID, parentErr = s.publicID("workload", parent)
	start.ProjectID, projectErr = s.publicID("project", project)
	start.CreatedAt, start.Age = created.Time, age.Time
	start.ActiveDeadline = time.Duration(deadline.Int64)

	return start, errors.Join(keyErr, parentErr, projectErr, status.apply(&start, s.publicID))
}
