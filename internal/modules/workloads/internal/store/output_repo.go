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
)

// OutputPart returns the stored part of a stream at the part's offset, or nil.
func (s *Store) OutputPart(
	ctx context.Context, part workloads.OutputPart,
) (*workloads.StoredPart, error) {
	var none *workloads.StoredPart

	instance, err := s.db.ID("workload_instance", part.InstanceID)
	if err != nil {
		return none, err
	}

	stored := workloads.StoredPart{
		Offset: part.Offset, Size: 0, Digest: "", ObjectName: "", ObjectNUID: "",
	}

	err = s.scan(ctx, []any{&stored.Size, &stored.Digest},
		`SELECT size, digest FROM workload_output_parts
		WHERE instance_id=$1 AND stream=$2 AND part_offset=$3`,
		instance, string(part.Stream), part.Offset)
	if errors.Is(err, sql.ErrNoRows) {
		return none, nil // The port answers nil without a part.
	}

	if err != nil {
		return none, fmt.Errorf("read output part: %w", err)
	}

	return &stored, nil
}

// OutputUsage counts what the part's instance takes. Only writes that still have
// time at now count.
func (s *Store) OutputUsage(
	ctx context.Context, part workloads.OutputPart, now time.Time,
) (domain.OutputUsage, error) {
	var usage domain.OutputUsage

	instance, err := s.db.ID("workload_instance", part.InstanceID)
	if err != nil {
		return usage, err
	}

	const totals = `SELECT
		(SELECT count(*) FROM workload_output_parts WHERE instance_id=$1 AND stream=$2),
		(SELECT CAST(coalesce(sum(size), 0) AS bigint) FROM workload_output_parts WHERE instance_id=$1),
		(SELECT coalesce(max(size), 0) FROM workload_content
			WHERE instance_id=$1 AND stream<>$2 AND state='writing' AND write_until>$3)`

	err = s.scan(ctx, []any{&usage.Parts, &usage.Stored, &usage.Writing}, totals,
		instance, string(part.Stream), s.db.TimeValue(now))
	if err != nil {
		return usage, fmt.Errorf("add up the output: %w", err)
	}

	return usage, nil
}

// MarkOutputMissing records that a stream of a locked instance misses something for
// good.
func (s *Store) MarkOutputMissing(
	ctx context.Context, instanceID string, stream workloads.Stream,
) error {
	instance, err := s.db.ID("workload_instance", instanceID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `INSERT INTO workload_outputs (instance_id, stream, complete_size, is_missing)
		VALUES ($1, $2, 0, true)
		ON CONFLICT (instance_id, stream) DO UPDATE SET is_missing=true`, instance, string(stream))
	if err == nil {
		err = s.exec(
			ctx,
			"UPDATE workload_instances SET is_output_missing=true WHERE id=$1",
			instance,
		)
	}

	if err != nil {
		return fmt.Errorf("mark output as missing: %w", err)
	}

	return nil
}

// AppendPart records a stored part with its content, and moves the end of its
// stream behind it.
func (s *Store) AppendPart(
	ctx context.Context, part workloads.OutputPart, contentID string,
) error {
	instance, instanceErr := s.db.ID("workload_instance", part.InstanceID)
	content, contentErr := s.db.ID("workload_content", contentID)

	err := errors.Join(instanceErr, contentErr)
	if err != nil {
		return err
	}

	// The stream's row comes first, because the part refers to it.
	err = s.exec(ctx, `INSERT INTO workload_outputs (instance_id, stream, complete_size, is_missing)
		VALUES ($1, $2, $3, false)
		ON CONFLICT (instance_id, stream) DO UPDATE SET complete_size=excluded.complete_size`,
		instance, string(part.Stream), part.Offset+part.Size)
	if err != nil {
		return fmt.Errorf("move the end of the output: %w", err)
	}

	err = s.exec(ctx, `INSERT INTO workload_output_parts
		(instance_id, stream, part_offset, size, digest, content_id) VALUES ($1, $2, $3, $4, $5, $6)`,
		instance, string(part.Stream), part.Offset, part.Size, part.Digest, content)
	if err != nil {
		return fmt.Errorf("record output part: %w", err)
	}

	return s.addHold(ctx, content, outputPartHoldOwner(instance, part.Stream, part.Offset))
}

// DiscardStreamContent marks everything that's still being written to a stream of
// an instance for the sweep to delete.
func (s *Store) DiscardStreamContent(
	ctx context.Context, instanceID string, stream workloads.Stream, now time.Time,
) error {
	instance, err := s.db.ID("workload_instance", instanceID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `UPDATE workload_content SET state='deleting', deleting_at=$1
		WHERE state='writing' AND instance_id=$2 AND stream=$3`,
		s.db.TimeValue(now), instance, string(stream))
	if err != nil {
		return fmt.Errorf("discard content: %w", err)
	}

	return nil
}

// PatchRef returns the stored patch reference of a locked instance, or nil.
func (s *Store) PatchRef(ctx context.Context, instanceID string) (*workloads.PatchRef, error) {
	var none *workloads.PatchRef

	var ref workloads.PatchRef

	key, err := s.db.ID("workload_instance", instanceID)
	if err == nil {
		err = s.scan(ctx, []any{&ref.Size, &ref.Digest},
			"SELECT size, digest FROM workload_patches WHERE instance_id=$1", key)
	}

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none, nil
	case err != nil:
		return none, fmt.Errorf("read patch ref: %w", err)
	}

	return &ref, nil
}

// SavePatch records the stored patch of a locked instance.
func (s *Store) SavePatch(ctx context.Context, instanceID string, content workloads.Content) error {
	instance, instanceErr := s.db.ID("workload_instance", instanceID)
	contentKey, contentErr := s.db.ID("workload_content", content.ID)

	err := errors.Join(instanceErr, contentErr)
	if err == nil {
		err = s.exec(ctx, `INSERT INTO workload_patches (instance_id, content_id, size, digest)
			VALUES ($1, $2, $3, $4)`, instance, contentKey, content.Size, content.Digest)
	}

	if err != nil {
		return fmt.Errorf("record patch: %w", err)
	}

	return s.addHold(ctx, contentKey, patchHoldOwner(instance))
}

// StoredPatch returns the patch of an instance of the project's workload.
func (s *Store) StoredPatch(
	ctx context.Context, projectID, workloadID, instanceID string,
) (workloads.StoredPatch, error) {
	var none workloads.StoredPatch

	project, projectErr := s.db.ID("project", projectID)
	parent, parentErr := s.db.ID("workload", workloadID)
	instance, instanceErr := s.db.ID("workload_instance", instanceID)

	err := errors.Join(projectErr, parentErr, instanceErr)
	if err != nil {
		return none, err
	}

	var (
		size               sql.NullInt64
		digest, name, nuid sql.NullString
	)

	err = s.scan(ctx, []any{&size, &digest, &name, &nuid},
		`SELECT p.size, p.digest, c.object_name, c.object_nuid
		FROM workload_instances s
		LEFT JOIN workload_patches p ON p.instance_id=s.id
		LEFT JOIN workload_content c ON c.id=p.content_id
		WHERE s.project_id=$1 AND s.workload_id=$2 AND s.id=$3`, project, parent, instance)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none, workloads.ErrWorkloadNotFound
	case err != nil:
		return none, fmt.Errorf("read patch: %w", err)
	case !size.Valid:
		return none, workloads.ErrNoPatch
	}

	return workloads.StoredPatch{
		Size: size.Int64, Digest: digest.String, ObjectName: name.String, ObjectNUID: nuid.String,
	}, nil
}
