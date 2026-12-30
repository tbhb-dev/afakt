// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

type workloadReader struct{ database dialect.Database }

// Record returns a project's workload even after it has ended.
func (s workloadReader) Record(ctx context.Context, projectID, id string) (workload.Record, error) {
	project, projectErr := s.database.ID("project", projectID)
	key, keyErr := s.database.ID("workload", id)

	err := errors.Join(projectErr, keyErr)
	if err != nil {
		return workload.Record{}, err
	}

	const query = `SELECT name, spec, created_at, first_claimed_at, ttl, last_reservation,
		worker_id, state, reason, termination_requested_at, terminated_at, ended_at, revision
		FROM workloads WHERE project_id=$1 AND id=$2`

	var (
		record                                         workload.Record
		name, worker, reason                           sql.NullString
		created, claimed, requested, terminated, ended dialect.Time
	)

	err = s.database.DB.QueryRowContext(ctx, query, project, key).Scan(
		&name, &record.Spec, &created, &claimed, &record.TTL, &record.LastReservation,
		&worker, &record.State, &reason, &requested, &terminated, &ended, &record.Revision,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return workload.Record{}, workload.ErrNotFound
	}

	if err != nil {
		return workload.Record{}, fmt.Errorf("read workload: %w", err)
	}

	record.Reason = reason.String
	record.ID, keyErr = s.database.PublicID("workload", key)
	record.ProjectID, projectErr = s.database.PublicID("project", project)
	record.Name, record.CreatedAt, record.FirstClaimedAt = name.String, created.Time, claimed.Time
	record.TerminationRequestedAt = requested.Time
	record.TerminatedAt, record.EndedAt = terminated.Time, ended.Time

	if worker.Valid {
		record.WorkerID, err = s.database.PublicID("worker", worker.String)
	}

	return record, errors.Join(keyErr, projectErr, err)
}
