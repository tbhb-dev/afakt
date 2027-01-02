// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const selectWorkloads = `SELECT id, project_id, name, spec, created_at, first_claimed_at, ttl,
	last_reservation, worker_id, state, reason, termination_requested_at, terminated_at, ended_at,
	revision, (SELECT s.id FROM workload_instances s WHERE s.workload_id=workloads.id
		ORDER BY s.created_at, s.id LIMIT 1) AS first_instance, workspace_commit, workspace_branch
	FROM workloads`

// workloadRow is one row of selectWorkloads.
type workloadRow struct {
	key, project                                   string
	record                                         workloads.WorkloadRecord
	name, worker, reason, firstInstance            sql.NullString
	commit, branch                                 sql.NullString
	created, claimed, requested, terminated, ended database.Time
}

func (r *workloadRow) targets() []any {
	return []any{
		&r.key, &r.project, &r.name, &r.record.Spec, &r.created, &r.claimed, &r.record.TTL,
		&r.record.LastReservation, &r.worker, &r.record.State, &r.reason, &r.requested,
		&r.terminated, &r.ended, &r.record.Revision, &r.firstInstance, &r.commit, &r.branch,
	}
}

func (s *Store) workloadRecord(row *workloadRow) (workloads.WorkloadRecord, error) {
	record := row.record

	var keyErr, projectErr, workerErr, instanceErr error

	record.ID, keyErr = s.db.PublicID("workload", row.key)
	record.ProjectID, projectErr = s.db.PublicID("project", row.project)

	if row.worker.Valid {
		record.WorkerID, workerErr = s.db.PublicID("worker", row.worker.String)
	}

	if row.firstInstance.Valid {
		record.FirstInstanceID, instanceErr = s.db.PublicID(
			"workload_instance",
			row.firstInstance.String,
		)
	}

	record.Name, record.Reason = row.name.String, row.reason.String
	record.Workspace = workloads.WorkspaceStatus{
		Commit: row.commit.String, Branch: row.branch.String,
	}
	record.CreatedAt, record.FirstClaimedAt = row.created.Time, row.claimed.Time
	record.TerminationRequestedAt = row.requested.Time
	record.TerminatedAt, record.EndedAt = row.terminated.Time, row.ended.Time

	return record, errors.Join(keyErr, projectErr, workerErr, instanceErr)
}

// GetWorkloadsByIDs returns the project's workloads with these IDs, also ones
// that have ended, in the order of their IDs.
func (s *Store) GetWorkloadsByIDs(
	ctx context.Context, projectID string, ids []string,
) ([]workloads.WorkloadRecord, error) {
	project, err := s.db.ID("project", projectID)
	if err != nil || len(ids) == 0 {
		return nil, err
	}

	args, places := []any{project}, make([]string, 0, len(ids))

	for _, id := range ids {
		key, err := s.db.ID("workload", id)
		if err != nil {
			return nil, err
		}

		args = append(args, key)
		places = append(places, "$"+strconv.Itoa(len(args)))
	}

	// The list has only the numbers of parameters.
	list := strings.Join(places, ",")
	query := selectWorkloads + " WHERE project_id=$1 AND id IN (" + list + ") ORDER BY id"

	var found []workloads.WorkloadRecord

	err = s.each(ctx, func(rows *sql.Rows) error {
		var row workloadRow

		err := rows.Scan(row.targets()...)
		if err != nil {
			return fmt.Errorf("read a workload: %w", err)
		}

		record, err := s.workloadRecord(&row)
		found = append(found, record)

		return err
	}, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list workloads: %w", err)
	}

	return found, nil
}

// SaveWorkload writes a locked workload, and raises its revision.
func (s *Store) SaveWorkload(ctx context.Context, record workloads.WorkloadRecord) error {
	key, keyErr := s.db.ID("workload", record.ID)
	worker, workerErr := s.db.OptionalID("worker", record.WorkerID)

	err := errors.Join(keyErr, workerErr)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `UPDATE workloads SET first_claimed_at=$2, worker_id=$3, state=$4,
		reason=$5, last_reservation=$6, termination_requested_at=$7, terminated_at=$8,
		ended_at=$9, revision=revision+1 WHERE id=$1`,
		key, s.db.TimeValue(record.FirstClaimedAt), worker, record.State,
		database.Optional(record.Reason), record.LastReservation,
		s.db.TimeValue(record.TerminationRequestedAt), s.db.TimeValue(record.TerminatedAt),
		s.db.TimeValue(record.EndedAt))
	if err != nil {
		return fmt.Errorf("save the workload: %w", err)
	}

	if !record.EndedAt.IsZero() {
		return s.releaseWorkloadInput(ctx, key)
	}

	return nil
}

func (s *Store) releaseWorkloadInput(ctx context.Context, key string) error {
	err := s.exec(ctx, `DELETE FROM workload_content_holds
		WHERE content_id=(SELECT stdin_workload_content_id FROM workloads WHERE id=$1)
		AND owner=$2`, key, inputHoldOwner(key))
	if err != nil {
		return fmt.Errorf("release workload input hold: %w", err)
	}

	err = s.exec(ctx, `UPDATE workloads SET stdin_workload_content_id=NULL
		WHERE id=$1 AND stdin_workload_content_id IS NOT NULL`, key)
	if err != nil {
		return fmt.Errorf("clear workload input: %w", err)
	}

	return nil
}

// SaveWorkspace writes what the workspace of a locked workload started with, and
// raises the workload's revision.
func (s *Store) SaveWorkspace(
	ctx context.Context, workloadID string, status workloads.WorkspaceStatus,
) error {
	key, err := s.db.ID("workload", workloadID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `UPDATE workloads SET workspace_commit=$2, workspace_branch=$3,
		revision=revision+1 WHERE id=$1`, key, status.Commit, database.Optional(status.Branch))
	if err != nil {
		return fmt.Errorf("record the workspace of the workload: %w", err)
	}

	return nil
}
