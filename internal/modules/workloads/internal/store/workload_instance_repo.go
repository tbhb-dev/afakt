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

// instanceColumns are an instance with both of its streams, in the order of targets.
const instanceColumns = `s.id, s.workload_id, s.project_id, s.request_namespace, s.request_key,
	s.request_digest, s.created_at, s.queued_at, s.command, s.active_deadline, s.is_exclusive,
	s.exclusive_text, s.state, s.revision, s.number, ` + instanceStatusColumns + `, ` + instanceOutputColumns

// selectInstance is a statement that reads instances, so that one statement reads each
// instance and its streams at one moment. columns follow those of the instance, and
// rest follows the joins.
func selectInstance(columns, rest string) string {
	return "SELECT " + instanceColumns + columns + ` FROM workload_instances s
		LEFT JOIN workload_outputs o ON o.instance_id=s.id AND o.stream='stdout'
		LEFT JOIN workload_outputs e ON e.instance_id=s.id AND e.stream='stderr' ` + rest
}

// instanceRow is one row of selectInstance.
type instanceRow struct {
	key, parent, project string
	instance             domain.InstanceRecord
	created, age         database.Time
	activeDeadline       sql.NullInt64
	status               instanceStatus
	stdout, stderr       streamStatus
}

func (r *instanceRow) targets(more ...any) []any {
	instance := &r.instance
	targets := append([]any{
		&r.key, &r.parent, &r.project, &instance.RequestNamespace, &instance.RequestKey,
		&instance.RequestDigest, &r.created, &r.age, &instance.Command, &r.activeDeadline,
		&instance.Exclusive, &instance.ExclusiveText, &instance.State, &instance.Revision,
		&instance.Number,
	}, r.status.targets()...)
	targets = append(targets, &instance.OutputMissing)
	targets = append(targets, r.stdout.targets()...)
	targets = append(targets, r.stderr.targets()...)

	return append(targets, more...)
}

func (s *Store) instanceRecord(row *instanceRow) (domain.InstanceRecord, error) {
	instance := row.instance

	var keyErr, parentErr, projectErr, workerErr error

	instance.ID, keyErr = s.db.PublicID("workload_instance", row.key)
	instance.WorkloadID, parentErr = s.db.PublicID("workload", row.parent)
	instance.ProjectID, projectErr = s.db.PublicID("project", row.project)

	if row.status.worker.Valid {
		instance.WorkerID, workerErr = s.db.PublicID("worker", row.status.worker.String)
	}

	row.status.apply(&instance)

	instance.CreatedAt, instance.Age = row.created.Time, row.age.Time
	instance.ActiveDeadline = time.Duration(row.activeDeadline.Int64)
	instance.Stdout, instance.Stderr = row.stdout.output(), row.stderr.output()
	instance.OutputMissing = instance.OutputMissing ||
		instance.Stdout.State() == workloads.StreamMissing ||
		instance.Stderr.State() == workloads.StreamMissing

	return instance, errors.Join(keyErr, parentErr, projectErr, workerErr)
}

// readInstance reads the one instance that rest selects, with more columns into more.
// It fails with [workloads.ErrWorkloadNotFound] without one.
func (s *Store) readInstance(
	ctx context.Context, columns string, more []any, rest string, args ...any,
) (domain.InstanceRecord, error) {
	var row instanceRow

	err := s.scan(ctx, row.targets(more...), selectInstance(columns, rest), args...)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.InstanceRecord{}, workloads.ErrWorkloadNotFound
	}

	if err != nil {
		return domain.InstanceRecord{}, fmt.Errorf("read workload instance: %w", err)
	}

	return s.instanceRecord(&row)
}

// listInstances reads every instance that rest selects.
func (s *Store) listInstances(
	ctx context.Context, rest string, args ...any,
) ([]domain.InstanceRecord, error) {
	var instances []domain.InstanceRecord

	err := s.each(ctx, func(rows *sql.Rows) error {
		var row instanceRow

		err := rows.Scan(row.targets()...)
		if err != nil {
			return fmt.Errorf("read an instance: %w", err)
		}

		instance, err := s.instanceRecord(&row)
		instances = append(instances, instance)

		return err
	}, selectInstance("", rest), args...)
	if err != nil {
		return nil, fmt.Errorf("list instances: %w", err)
	}

	return instances, nil
}

// ReadInstance reads one instance, including an ended one, within its workload and
// project, without a lock.
func (s *Store) ReadInstance(
	ctx context.Context, projectID, workloadID, instanceID string,
) (workloads.Instance, error) {
	project, projectErr := s.db.ID("project", projectID)
	parent, parentErr := s.db.ID("workload", workloadID)
	key, keyErr := s.db.ID("workload_instance", instanceID)

	err := errors.Join(projectErr, parentErr, keyErr)
	if err != nil {
		return workloads.Instance{}, err
	}

	instance, err := s.readInstance(ctx, "", nil,
		"WHERE s.project_id=$1 AND s.workload_id=$2 AND s.id=$3", project, parent, key)
	if err == nil {
		// An ended instance takes no new patch, so this second read can't contradict it.
		instance.Patch.Stored, err = s.PatchRef(ctx, instanceID)
	}

	return instance.Instance, err
}
