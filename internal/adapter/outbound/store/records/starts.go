// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Start reads one start, including an ended one, within its workload and project.
func (s workloadReader) Start(
	ctx context.Context, projectID, workloadID, id string,
) (workload.Start, error) {
	project, projectErr := s.database.ID("project", projectID)
	parent, parentErr := s.database.ID("workload", workloadID)
	key, keyErr := s.database.ID("workload_start", id)

	err := errors.Join(projectErr, parentErr, keyErr)
	if err != nil {
		return workload.Start{}, err
	}

	// One statement reads the start and both of its streams at one moment.
	const query = `SELECT request_namespace, request_key, request_digest, created_at, queued_at,
		command, active_deadline, is_exclusive, exclusive_text, state, revision, ` + startStatusColumns + `,
		` + startOutputColumns + `
		FROM workload_starts
		LEFT JOIN workload_outputs o ON o.start_id=workload_starts.id AND o.stream='stdout'
		LEFT JOIN workload_outputs e ON e.start_id=workload_starts.id AND e.stream='stderr'
		WHERE project_id=$1 AND workload_id=$2 AND id=$3`

	var (
		start          workload.Start
		created, age   dialect.Time
		deadline       sql.NullInt64
		status         startStatus
		stdout, stderr streamStatus
	)

	targets := append([]any{
		&start.RequestNamespace, &start.RequestKey, &start.RequestDigest, &created, &age,
		&start.Command,
		&deadline, &start.Exclusive, &start.ExclusiveText, &start.State, &start.Revision,
	}, status.targets()...)
	targets = append(targets, &start.OutputMissing)
	targets = append(targets, stdout.targets()...)

	err = s.database.DB.QueryRowContext(ctx, query, project, parent, key).
		Scan(append(targets, stderr.targets()...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return workload.Start{}, workload.ErrNotFound
	}

	if err != nil {
		return workload.Start{}, fmt.Errorf("read workload start: %w", err)
	}

	start.ID, keyErr = s.database.PublicID("workload_start", key)
	start.WorkloadID, parentErr = s.database.PublicID("workload", parent)
	start.ProjectID, projectErr = s.database.PublicID("project", project)
	start.CreatedAt, start.Age = created.Time, age.Time
	start.ActiveDeadline = time.Duration(deadline.Int64)
	start.Stdout, start.Stderr = stdout.output(), stderr.output()
	start.OutputMissing = start.OutputMissing ||
		start.Stdout.State() == workload.StreamMissing ||
		start.Stderr.State() == workload.StreamMissing

	statusErr := status.apply(&start, s.database.PublicID)

	return start, errors.Join(keyErr, parentErr, projectErr, statusErr)
}
