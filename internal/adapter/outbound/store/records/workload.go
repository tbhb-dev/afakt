// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// InsertWorkload creates a resource with revision one. The domain supplies the ID.
func (s Store) InsertWorkload(ctx context.Context, record workload.Resource) error {
	resource := record.Workload
	key, keyErr := s.databaseID("workload", resource.ID)
	project, projectErr := s.databaseID("project", record.ProjectID)
	spec, specErr := json.Marshal(resource.Spec) //nolint:musttag // Preserve the spec field names.

	var workspace any

	var workspaceErr error

	if resource.WorkspaceID != "" {
		workspace, workspaceErr = s.databaseID("workspace", resource.WorkspaceID)
	}

	err := errors.Join(keyErr, projectErr, workspaceErr, specErr)
	if err != nil {
		return fmt.Errorf("prepare workload: %w", err)
	}

	const query = `INSERT INTO workloads
		(id, project_id, type, state, workspace_id, lease_generation, spec_document, status_document)
		VALUES ($1,$2,$3,$4,$5,$6,$7,'{}')`

	exec := s.db.ExecContext
	if s.tx != nil {
		exec = s.tx.ExecContext
	}

	_, err = exec(ctx, query,
		key, project, record.Type, resource.State, workspace, resource.Generation, string(spec),
	)

	return errors.Join(err)
}

// ReadWorkload reads the lifecycle and specification of a workload resource.
func (s Store) ReadWorkload(ctx context.Context, identifier string) (workload.Resource, error) {
	var (
		record                  workload.Resource
		workspace               sql.NullString
		project, storedID, spec string
	)

	key, err := s.databaseID("workload", identifier)
	if err != nil {
		return record, err
	}

	const query = `SELECT id, project_id, type, state, workspace_id, lease_generation, spec_document, revision
		FROM workloads WHERE id=$1`

	resource := &record.Workload

	err = s.db.QueryRowContext(ctx, query, key).Scan(
		&storedID, &project, &record.Type, &resource.State, &workspace, &resource.Generation, &spec, &record.Revision,
	)
	if err != nil {
		return record, fmt.Errorf("read workload: %w", err)
	}

	//nolint:musttag // Preserve the spec field names.
	specErr := json.Unmarshal([]byte(spec), &resource.Spec)
	resource.ID, err = s.publicID("workload", storedID)

	var projectErr, workspaceErr error

	record.ProjectID, projectErr = s.publicID("project", project)

	if workspace.Valid {
		resource.WorkspaceID, workspaceErr = s.publicID("workspace", workspace.String)
	}

	return record, errors.Join(specErr, err, projectErr, workspaceErr)
}

// UpdateWorkloadState applies a transition under the expected owner and state.
// Adoption advances the generation without changing the state.
// Transition validation permits entering Busy only from Idle or WorkloadProvisioning.
// The state predicate atomically matches that validated source when claiming.
func (s Store) UpdateWorkloadState(
	ctx context.Context, owner workload.Owner, from, next workload.State, generation uint64,
) error {
	if from != next || generation == owner.Generation {
		var current workload.Workload

		current.State, current.Generation = from, owner.Generation

		_, err := current.Transition(next, generation)
		if err != nil {
			return fmt.Errorf("transition workload: %w", err)
		}
	}

	key, err := s.databaseID("workload", owner.WorkloadID)
	if err != nil {
		return err
	}

	now := "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')"
	if s.postgres {
		now = "now()"
	}

	query := `UPDATE workloads SET state=$1, lease_generation=$2, revision=revision+1,
		updated_at=` + now + `, terminated_at=CASE WHEN $1='terminated' THEN ` + now + ` ELSE terminated_at END
		WHERE id=$3 AND lease_generation=$4 AND state=$5
		AND lease_generation BETWEEN $2-1 AND $2 AND state NOT IN ('terminated','lost') RETURNING revision`

	var revision int64

	row := s.db.QueryRowContext
	if s.tx != nil {
		row = s.tx.QueryRowContext
	}

	err = row(ctx, query, next, generation, key, owner.Generation, from).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return workload.ErrStaleGeneration
	}

	return errors.Join(err)
}
