// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// startColumns are a start with both of its streams, in the order of targets.
const startColumns = `s.id, s.workload_id, s.project_id, s.request_namespace, s.request_key,
	s.request_digest, s.created_at, s.queued_at, s.command, s.active_deadline, s.is_exclusive,
	s.exclusive_text, s.state, s.revision, ` + startStatusColumns + `, ` + startOutputColumns

// selectStart is a statement that reads starts, so that one statement reads each
// start and its streams at one moment. columns follow those of the start, and
// rest follows the joins.
func selectStart(columns, rest string) string {
	return "SELECT " + startColumns + columns + ` FROM workload_starts s
		LEFT JOIN workload_outputs o ON o.start_id=s.id AND o.stream='stdout'
		LEFT JOIN workload_outputs e ON e.start_id=s.id AND e.stream='stderr' ` + rest
}

// startRow is one row of selectStart.
type startRow struct {
	key, parent, project string
	start                domain.StartRecord
	created, age         database.Time
	activeDeadline       sql.NullInt64
	status               startStatus
	stdout, stderr       streamStatus
}

func (r *startRow) targets(more ...any) []any {
	start := &r.start
	targets := append([]any{
		&r.key, &r.parent, &r.project, &start.RequestNamespace, &start.RequestKey,
		&start.RequestDigest, &r.created, &r.age, &start.Command, &r.activeDeadline,
		&start.Exclusive, &start.ExclusiveText, &start.State, &start.Revision,
	}, r.status.targets()...)
	targets = append(targets, &start.OutputMissing)
	targets = append(targets, r.stdout.targets()...)
	targets = append(targets, r.stderr.targets()...)

	return append(targets, more...)
}

func (s *Store) startRecord(row *startRow) (domain.StartRecord, error) {
	start := row.start

	var keyErr, parentErr, projectErr, workerErr error

	start.ID, keyErr = s.db.PublicID("workload_start", row.key)
	start.WorkloadID, parentErr = s.db.PublicID("workload", row.parent)
	start.ProjectID, projectErr = s.db.PublicID("project", row.project)

	if row.status.worker.Valid {
		start.WorkerID, workerErr = s.db.PublicID("worker", row.status.worker.String)
	}

	row.status.apply(&start)

	start.CreatedAt, start.Age = row.created.Time, row.age.Time
	start.ActiveDeadline = time.Duration(row.activeDeadline.Int64)
	start.Stdout, start.Stderr = row.stdout.output(), row.stderr.output()
	start.OutputMissing = start.OutputMissing ||
		start.Stdout.State() == workloads.StreamMissing ||
		start.Stderr.State() == workloads.StreamMissing

	return start, errors.Join(keyErr, parentErr, projectErr, workerErr)
}

// readStart reads the one start that rest selects, with more columns into more.
// It fails with [workloads.ErrWorkloadNotFound] without one.
func (s *Store) readStart(
	ctx context.Context, columns string, more []any, rest string, args ...any,
) (domain.StartRecord, error) {
	var row startRow

	err := s.scan(ctx, row.targets(more...), selectStart(columns, rest), args...)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.StartRecord{}, workloads.ErrWorkloadNotFound
	}

	if err != nil {
		return domain.StartRecord{}, fmt.Errorf("read workload start: %w", err)
	}

	return s.startRecord(&row)
}

// listStarts reads every start that rest selects.
func (s *Store) listStarts(
	ctx context.Context, rest string, args ...any,
) ([]domain.StartRecord, error) {
	var starts []domain.StartRecord

	err := s.each(ctx, func(rows *sql.Rows) error {
		var row startRow

		err := rows.Scan(row.targets()...)
		if err != nil {
			return fmt.Errorf("read a start: %w", err)
		}

		start, err := s.startRecord(&row)
		starts = append(starts, start)

		return err
	}, selectStart("", rest), args...)
	if err != nil {
		return nil, fmt.Errorf("list starts: %w", err)
	}

	return starts, nil
}

// ReadStart reads one start, including an ended one, within its workload and
// project, without a lock.
func (s *Store) ReadStart(
	ctx context.Context, projectID, workloadID, startID string,
) (workloads.Start, error) {
	project, projectErr := s.db.ID("project", projectID)
	parent, parentErr := s.db.ID("workload", workloadID)
	key, keyErr := s.db.ID("workload_start", startID)

	err := errors.Join(projectErr, parentErr, keyErr)
	if err != nil {
		return workloads.Start{}, err
	}

	start, err := s.readStart(ctx, "", nil,
		"WHERE s.project_id=$1 AND s.workload_id=$2 AND s.id=$3", project, parent, key)

	return start.Start, err
}
