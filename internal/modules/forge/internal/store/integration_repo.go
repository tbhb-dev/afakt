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

// AddIntegration returns the integration of a project and a connection, which
// it inserts if there's none.
func (s *Store) AddIntegration(
	ctx context.Context, projectID string, connection forge.Connection, attribution app.Attribution,
) (forge.Integration, error) {
	integration := forge.Integration{
		ID: "", ProjectID: projectID,
		ProviderID: connection.ProviderID, ConnectionID: connection.ID,
	}

	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return forge.Integration{}, fmt.Errorf("reach the database: %w", err)
	}

	identifier, key, idErr := s.newID(forge.IntegrationKind, attribution)
	project, projectErr := s.db.ID(history.Project.IDPrefix(), projectID)
	provider, providerErr := s.db.ID(forge.ProviderKind.IDPrefix(), connection.ProviderID)
	connectionKey, connectionErr := s.db.ID(forge.ConnectionKind.IDPrefix(), connection.ID)

	err = errors.Join(idErr, projectErr, providerErr, connectionErr)
	if err != nil {
		return forge.Integration{}, fmt.Errorf("prepare integration: %w", err)
	}

	const insert = `INSERT INTO integrations
		(id, created_at, updated_at, project_id, forge_installation_id, forge_provider_id)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (project_id, forge_installation_id) DO NOTHING RETURNING id`

	at := s.db.TimeValue(attribution.At)

	isNew, err := inserted(ctx, transaction, insert, key, at, at, project, connectionKey, provider)
	if err != nil {
		return forge.Integration{}, err
	}

	if isNew {
		integration.ID = identifier

		return integration, s.record(ctx, revision(forge.IntegrationKind, identifier, projectID, 1,
			history.Field{Name: "forgeProviderID", Value: connection.ProviderID},
			history.Field{Name: "forgeConnectionID", Value: connection.ID}), attribution)
	}

	// A new statement sees what another transaction has just committed.
	const read = "SELECT id FROM integrations WHERE project_id=$1 AND forge_installation_id=$2"

	err = transaction.QueryRowContext(ctx, read, project, connectionKey).Scan(&integration.ID)
	if err != nil {
		return forge.Integration{}, fmt.Errorf("read integration: %w", err)
	}

	err = s.publicID(forge.IntegrationKind, &integration.ID)
	if err != nil {
		return forge.Integration{}, err
	}

	return integration, nil
}
