// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// AddIntegration returns the integration of a project and an installation, which
// it inserts if there's none.
func (s *Store) AddIntegration(
	ctx context.Context, projectID string, installation forge.Installation, stamp app.Stamp,
) (forge.Integration, error) {
	integration := forge.Integration{
		ID: "", ProjectID: projectID,
		ConnectionID: installation.ConnectionID, InstallationID: installation.ID,
	}

	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return forge.Integration{}, fmt.Errorf("reach the database: %w", err)
	}

	identifier, key, idErr := s.newID(forge.IntegrationKind, stamp)
	project, projectErr := s.db.ID(history.Project.IDPrefix(), projectID)
	connection, connectionErr := s.db.ID(forge.ConnectionKind.IDPrefix(), installation.ConnectionID)
	installed, installationErr := s.db.ID(forge.InstallationKind.IDPrefix(), installation.ID)

	err = errors.Join(idErr, projectErr, connectionErr, installationErr)
	if err != nil {
		return forge.Integration{}, fmt.Errorf("prepare integration: %w", err)
	}

	const insert = `INSERT INTO integrations
		(id, created_at, updated_at, project_id, forge_installation_id, forge_connection_id)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (project_id, forge_installation_id) DO NOTHING RETURNING id`

	at := s.db.TimeValue(stamp.At)

	isNew, err := inserted(ctx, transaction, insert, key, at, at, project, installed, connection)
	if err != nil {
		return forge.Integration{}, err
	}

	if isNew {
		integration.ID = identifier

		return integration, s.record(ctx, revision(forge.IntegrationKind, identifier, projectID, 1,
			history.Field{Name: "forgeConnectionID", Value: installation.ConnectionID},
			history.Field{Name: "forgeInstallationID", Value: installation.ID}), stamp)
	}

	// A new statement sees what another transaction has just committed.
	const read = "SELECT id FROM integrations WHERE project_id=$1 AND forge_installation_id=$2"

	err = transaction.QueryRowContext(ctx, read, project, installed).Scan(&integration.ID)
	if err != nil {
		return forge.Integration{}, fmt.Errorf("read integration: %w", err)
	}

	err = s.publicID(forge.IntegrationKind, &integration.ID)
	if err != nil {
		return forge.Integration{}, err
	}

	return integration, nil
}
