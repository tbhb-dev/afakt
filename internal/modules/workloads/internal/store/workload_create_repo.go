// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"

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
		err := s.insertWorkload(ctx, parent, project, workload)
		if err != nil {
			return err
		}

		return s.insertInstance(ctx, instance, imageDigest)
	})

	switch {
	case err == nil:
		return workloads.CreatedWorkload{
			WorkloadID: workload.ID, InstanceID: instance.ID, WeakerIsolation: "",
		}, nil
	case errors.Is(err, workloads.ErrWorkloadNameInUse),
		errors.Is(err, workloads.ErrWorkloadRequestConflict):
		// Roll back the attempted pair before reading the request that won.
		return s.createdWorkload(ctx, project, instance, err)
	default:
		return none, err
	}
}

// EarlierWorkload returns the workload that an earlier request with the key of instance
// made, or otherwise if there's none. It fails with [workloads.ErrWorkloadRequestConflict]
// if that request had other values.
func (s *Store) EarlierWorkload(
	ctx context.Context, projectID string, instance workloads.Instance, otherwise error,
) (workloads.CreatedWorkload, error) {
	project, err := s.db.ID("project", projectID)
	if err != nil {
		return workloads.CreatedWorkload{}, errors.Join(err)
	}

	return s.createdWorkload(ctx, project, instance, otherwise)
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

	profile, err := s.profileOf(ctx, parent)
	if err != nil {
		return err
	}

	return s.writeOne(ctx, workloads.ErrWorkloadRequestConflict, `INSERT INTO workload_instances
		(id, workload_id, project_id, request_namespace, request_key, request_digest,
		 created_at, queued_at, command, image_digest, llm_profile, is_exclusive, state, revision,
		 number)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,false,'waiting',1,
		 (SELECT coalesce(max(number),0)+1 FROM workload_instances WHERE workload_id=$2))
		ON CONFLICT (project_id,request_namespace,request_key) DO NOTHING RETURNING id`,
		key, parent, project, instance.RequestNamespace, instance.RequestKey,
		instance.RequestDigest, s.db.TimeValue(instance.CreatedAt),
		s.db.TimeValue(instance.Age), instance.Command, imageDigest, database.Optional(profile))
}

// profileOf is the profile for model requests that the workload's spec names now,
// or empty. A new instance keeps it.
func (s *Store) profileOf(ctx context.Context, workloadKey string) (string, error) {
	var (
		spec  string
		asked workloads.JobSpec
	)

	err := s.scan(ctx, []any{&spec}, "SELECT spec FROM workloads WHERE id=$1", workloadKey)
	if err != nil {
		return "", fmt.Errorf("read the workload's model profile: %w", err)
	}

	// The spec holds private commands, so no error here quotes it.
	if json.Unmarshal([]byte(spec), &asked) != nil {
		return "", errUnreadableSpec
	}

	return asked.LLMProfile, nil
}

// insertWorkload writes the row of a new workload, with its reference to its input.
func (s *Store) insertWorkload(
	ctx context.Context, key, project string, workload workloads.WorkloadRecord,
) error {
	input, err := s.referInput(ctx, project, workload.StdinContent)
	if err != nil {
		return err
	}

	err = s.writeOne(ctx, workloads.ErrWorkloadNameInUse, `INSERT INTO workloads
		(id, project_id, name, spec, created_at, ttl, state, revision, stdin_workload_content_id)
		VALUES ($1,$2,$3,$4,$5,$6,'waiting',1,$7) ON CONFLICT DO NOTHING RETURNING id`,
		key, project, database.Optional(workload.Name), string(workload.Spec),
		s.db.TimeValue(workload.CreatedAt), int64(workload.TTL), input)
	if err != nil || !input.Valid {
		return err
	}

	return s.addHold(ctx, input.String, inputHoldOwner(key))
}

// referInput returns the key of the input that a new workload refers to, once it
// holds the lock that a sweep takes before it marks content. A reference to an
// input that isn't available, or that has another size or digest, is
// [workloads.ErrContentNotAvailable].
func (s *Store) referInput(
	ctx context.Context, project string, ref *workloads.ContentRef,
) (sql.NullString, error) {
	var none sql.NullString

	if ref == nil {
		return none, nil
	}

	key, err := s.db.ID("workload_content", ref.ID)
	if err != nil {
		return none, workloads.ErrContentNotAvailable
	}

	query := `SELECT id FROM workload_content WHERE id=$1 AND project_id=$2
		AND instance_id IS NULL AND state='available' AND size=$3 AND digest=$4` + s.db.ForUpdate()

	err = s.writeOne(ctx, workloads.ErrContentNotAvailable, query,
		key, project, ref.Size, ref.Digest)

	return sql.NullString{String: key, Valid: true}, err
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
		WorkloadID:      workloadID,
		InstanceID:      instanceID,
		WeakerIsolation: "",
	}, errors.Join(
		parentErr,
		instanceErr,
	)
}
