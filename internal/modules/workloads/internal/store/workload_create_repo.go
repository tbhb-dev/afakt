// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// CreateWorkload writes the workload and first instance together. An already
// committed request gets the same pair of IDs if its digest matches.
func (s *Store) CreateWorkload(
	ctx context.Context,
	workload workloads.WorkloadRecord,
	instance workloads.Instance,
	imageDigest string,
) (workloads.CreatedWorkload, error) {
	var none workloads.CreatedWorkload

	parent, parentErr := s.db.ID("workload", workload.ID)
	project, projectErr := s.db.ID("project", workload.ProjectID)

	err := errors.Join(parentErr, projectErr)
	if err != nil {
		return none, err
	}

	err = s.InTx(ctx, func(ctx context.Context) error {
		err := s.writeOne(ctx, workloads.ErrWorkloadNameInUse, `INSERT INTO workloads
			(id, project_id, name, spec, created_at, ttl, state, revision)
			VALUES ($1,$2,$3,$4,$5,$6,'waiting',1) ON CONFLICT DO NOTHING RETURNING id`,
			parent, project, database.Optional(workload.Name), string(workload.Spec),
			s.db.TimeValue(workload.CreatedAt), int64(workload.TTL))
		if err != nil {
			return err
		}

		return s.insertInstance(ctx, instance, imageDigest)
	})

	switch {
	case err == nil:
		return workloads.CreatedWorkload{WorkloadID: workload.ID, InstanceID: instance.ID}, nil
	case errors.Is(err, workloads.ErrWorkloadNameInUse),
		errors.Is(err, workloads.ErrWorkloadRequestConflict):
		// Roll back the attempted pair before reading the request that won.
		return s.createdWorkload(ctx, project, instance, err)
	default:
		return none, err
	}
}

// CreateInstance writes a waiting instance of a workload, with the workload locked,
// and gives it the workload's next number. It fails while the workload has an
// instance that hasn't ended.
func (s *Store) CreateInstance(
	ctx context.Context, instance workloads.Instance, imageDigest string,
) error {
	return s.InTx(ctx, func(ctx context.Context) error {
		_, err := s.LockWorkload(ctx, instance.WorkloadID)
		if err != nil {
			return err
		}

		return s.insertInstance(ctx, instance, imageDigest)
	})
}

// insertInstance writes a waiting instance in a transaction that holds its
// workload. The instances of a workload stay, so the next number is always new.
func (s *Store) insertInstance(
	ctx context.Context, instance workloads.Instance, imageDigest string,
) error {
	key, keyErr := s.db.ID("workload_instance", instance.ID)
	parent, parentErr := s.db.ID("workload", instance.WorkloadID)
	project, projectErr := s.db.ID("project", instance.ProjectID)

	err := errors.Join(keyErr, parentErr, projectErr)
	if err != nil {
		return err
	}

	return s.writeOne(ctx, workloads.ErrWorkloadRequestConflict, `INSERT INTO workload_instances
		(id, workload_id, project_id, request_namespace, request_key, request_digest,
		 created_at, queued_at, command, image_digest, is_exclusive, state, revision, number)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,false,'waiting',1,
		 (SELECT coalesce(max(number),0)+1 FROM workload_instances WHERE workload_id=$2))
		ON CONFLICT (project_id,request_namespace,request_key) DO NOTHING RETURNING id`,
		key, parent, project, instance.RequestNamespace, instance.RequestKey,
		instance.RequestDigest, s.db.TimeValue(instance.CreatedAt),
		s.db.TimeValue(instance.Age), instance.Command, imageDigest)
}

func (s *Store) createdWorkload(
	ctx context.Context, project string, instance workloads.Instance, conflict error,
) (workloads.CreatedWorkload, error) {
	var (
		none                workloads.CreatedWorkload
		parent, key, digest string
	)

	err := s.scan(ctx, []any{&parent, &key, &digest}, `SELECT workload_id, id, request_digest
		FROM workload_instances WHERE project_id=$1 AND request_namespace=$2 AND request_key=$3`,
		project, instance.RequestNamespace, instance.RequestKey)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none, conflict
	case err != nil:
		return none, err
	case digest != instance.RequestDigest:
		return none, workloads.ErrWorkloadRequestConflict
	}

	workloadID, parentErr := s.db.PublicID("workload", parent)
	instanceID, instanceErr := s.db.PublicID("workload_instance", key)

	return workloads.CreatedWorkload{
		WorkloadID: workloadID,
		InstanceID: instanceID,
	}, errors.Join(
		parentErr,
		instanceErr,
	)
}
