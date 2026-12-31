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
	revision, deletion_worker_id, deletion_control_no, files_left_path, files_left_reason,
	(SELECT s.id FROM workload_instances s WHERE s.workload_id=workloads.id
		ORDER BY s.created_at, s.id LIMIT 1) AS first_instance FROM workloads`

// workloadRow is one row of selectWorkloads.
type workloadRow struct {
	key, project                                   string
	record                                         workloads.WorkloadRecord
	name, worker, reason, firstInstance            sql.NullString
	deleter, leftPath, leftReason                  sql.NullString
	deletion                                       sql.NullInt64
	created, claimed, requested, terminated, ended database.Time
}

func (r *workloadRow) targets() []any {
	return []any{
		&r.key, &r.project, &r.name, &r.record.Spec, &r.created, &r.claimed, &r.record.TTL,
		&r.record.LastReservation, &r.worker, &r.record.State, &r.reason, &r.requested,
		&r.terminated, &r.ended, &r.record.Revision, &r.deleter, &r.deletion, &r.leftPath,
		&r.leftReason, &r.firstInstance,
	}
}

func (s *Store) workloadRecord(row *workloadRow) (workloads.WorkloadRecord, error) {
	record := row.record

	var keyErr, projectErr, workerErr, deleterErr, instanceErr error

	record.ID, keyErr = s.db.PublicID("workload", row.key)
	record.ProjectID, projectErr = s.db.PublicID("project", row.project)

	if row.worker.Valid {
		record.WorkerID, workerErr = s.db.PublicID("worker", row.worker.String)
	}

	if row.deleter.Valid {
		record.DeletionWorkerID, deleterErr = s.db.PublicID("worker", row.deleter.String)
	}

	record.DeletionControl = row.deletion.Int64
	record.FilesLeft = workloads.FilesLeft{Path: row.leftPath.String, Reason: row.leftReason.String}

	if row.firstInstance.Valid {
		record.FirstInstanceID, instanceErr = s.db.PublicID(
			"workload_instance",
			row.firstInstance.String,
		)
	}

	record.Name, record.Reason = row.name.String, row.reason.String
	record.CreatedAt, record.FirstClaimedAt = row.created.Time, row.claimed.Time
	record.TerminationRequestedAt = row.requested.Time
	record.TerminatedAt, record.EndedAt = row.terminated.Time, row.ended.Time

	return record, errors.Join(keyErr, projectErr, workerErr, deleterErr, instanceErr)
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

// left stores the reason of files left, which can be empty, only with their path.
func left(files workloads.FilesLeft) sql.NullString {
	return sql.NullString{String: files.Reason, Valid: files.Path != ""}
}

// SaveWorkload writes a locked workload, and raises its revision.
func (s *Store) SaveWorkload(ctx context.Context, record workloads.WorkloadRecord) error {
	key, keyErr := s.db.ID("workload", record.ID)
	worker, workerErr := s.db.OptionalID("worker", record.WorkerID)
	deleter, deleterErr := s.db.OptionalID("worker", record.DeletionWorkerID)

	err := errors.Join(keyErr, workerErr, deleterErr)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `UPDATE workloads SET first_claimed_at=$2, worker_id=$3, state=$4,
		reason=$5, last_reservation=$6, termination_requested_at=$7, terminated_at=$8,
		ended_at=$9, deletion_worker_id=$10, deletion_control_no=$11, files_left_path=$12,
		files_left_reason=$13, revision=revision+1 WHERE id=$1`,
		key, s.db.TimeValue(record.FirstClaimedAt), worker, record.State,
		database.Optional(record.Reason), record.LastReservation,
		s.db.TimeValue(record.TerminationRequestedAt), s.db.TimeValue(record.TerminatedAt),
		s.db.TimeValue(record.EndedAt), deleter, positive(record.DeletionControl),
		database.Optional(record.FilesLeft.Path), left(record.FilesLeft))
	if err != nil {
		return fmt.Errorf("save the workload: %w", err)
	}

	return nil
}
