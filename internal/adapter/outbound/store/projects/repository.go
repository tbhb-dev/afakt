// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package projects

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/integration"
)

// FindRepository reads the repository that the forge at this address knows by
// this ID, however the address is spelled.
func (s Store) FindRepository(
	ctx context.Context, forgeAddress, externalID string,
) (integration.Repository, error) {
	address, err := integration.ParseAddress(forgeAddress)
	if err != nil {
		return integration.Repository{}, fmt.Errorf("find repository: %w", err)
	}

	return s.readRepository(ctx, s.database.DB, address, externalID)
}

// queryer is the pool or a transaction.
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// readRepository reads by the forge's address, in its one spelling.
func (s Store) readRepository(
	ctx context.Context, database queryer, address, externalID string,
) (integration.Repository, error) {
	const query = `SELECT r.id, r.project_id, r.integration_id, r.revision, r.external_id,
		r.name, r.address, r.default_branch, r.created_at, r.updated_at,
		i.id, i.external_id, i.account_name, c.id, c.kind, c.address
		FROM repositories AS r
		JOIN forge_connections AS c ON c.id=r.forge_connection_id
		JOIN integrations AS g ON g.id=r.integration_id
		JOIN forge_installations AS i ON i.id=g.forge_installation_id
		WHERE r.forge_address=$1 AND r.external_id=$2`

	var (
		record           integration.Repository
		branch           sql.NullString
		created, updated dialect.Time
	)

	installation := &record.Installation

	err := database.QueryRowContext(ctx, query, address, externalID).Scan(
		&record.ID, &record.ProjectID, &record.IntegrationID, &record.Revision, &record.ExternalID,
		&record.Name, &record.Address, &branch, &created, &updated,
		&installation.ID, &installation.ExternalID, &installation.Account,
		&installation.ConnectionID, &installation.Forge.Kind, &installation.Forge.Address,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return integration.Repository{}, integration.ErrNotFound
	}

	if err != nil {
		return integration.Repository{}, fmt.Errorf("read repository: %w", err)
	}

	record.DefaultBranch = branch.String
	record.CreatedAt, record.UpdatedAt = created.Time, updated.Time

	for _, part := range []struct {
		id   *string
		kind history.Kind
	}{
		{&record.ID, integration.RepositoryKind},
		{&record.ProjectID, history.Project},
		{&record.IntegrationID, integration.IntegrationKind},
		{&installation.ID, integration.InstallationKind},
		{&installation.ConnectionID, integration.ConnectionKind},
	} {
		*part.id, err = s.database.PublicID(part.kind.IDPrefix(), *part.id)
		if err != nil {
			return integration.Repository{}, fmt.Errorf("read repository: %w", err)
		}
	}

	return record, nil
}
