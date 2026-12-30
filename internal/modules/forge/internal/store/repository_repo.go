// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/modules/forge/internal/app"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/history"
)

// AddRepository inserts a repository of an integration. A repository of a forge
// is in one project only: if a project has it already, it returns a
// [forge.TakenError].
func (s *Store) AddRepository(
	ctx context.Context, integration forge.Integration, wanted forge.NewRepository, stamp app.Stamp,
) error {
	transaction, err := s.db.Tx(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	identifier, key, idErr := s.newID(forge.RepositoryKind, stamp)
	project, projectErr := s.db.ID(history.Project.IDPrefix(), integration.ProjectID)
	integrated, integrationErr := s.db.ID(forge.IntegrationKind.IDPrefix(), integration.ID)
	connection, connectionErr := s.db.ID(forge.ConnectionKind.IDPrefix(), integration.ConnectionID)

	err = errors.Join(idErr, projectErr, integrationErr, connectionErr)
	if err != nil {
		return fmt.Errorf("prepare repository: %w", err)
	}

	const insert = `INSERT INTO repositories (id, created_at, updated_at,
		forge_address, external_id, project_id, integration_id, forge_connection_id, name, address)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (forge_address, external_id) DO NOTHING RETURNING id`

	at := s.db.TimeValue(stamp.At)

	isNew, err := inserted(ctx, transaction, insert, key, at, at, wanted.ForgeAddress,
		wanted.ExternalID, project, integrated, connection, wanted.Name, wanted.Address)
	if err != nil {
		return err
	}

	if !isNew {
		return taken(ctx, transaction, wanted, project)
	}

	return s.record(ctx, revision(forge.RepositoryKind, identifier, integration.ProjectID, 1,
		history.Field{Name: "integrationID", Value: integration.ID},
		history.Field{Name: "externalID", Value: wanted.ExternalID},
		history.Field{Name: "name", Value: wanted.Name},
		history.Field{Name: "address", Value: wanted.Address}), stamp)
}

// taken is the refusal of a repository that a project has already. It reads in a
// new statement, which sees what another transaction has just committed.
func taken(
	ctx context.Context, transaction database.Querier, wanted forge.NewRepository, project string,
) error {
	const query = "SELECT project_id FROM repositories WHERE forge_address=$1 AND external_id=$2"

	var owner string

	err := transaction.QueryRowContext(ctx, query, wanted.ForgeAddress, wanted.ExternalID).
		Scan(&owner)
	if err != nil {
		return fmt.Errorf("read repository: %w", err)
	}

	return forge.TakenError{SameProject: owner == project}
}

// FindRepository reads by the forge's address, in its one spelling.
func (s *Store) FindRepository(
	ctx context.Context, forgeAddress, externalID string,
) (forge.Repository, error) {
	const query = `SELECT r.id, r.project_id, r.integration_id, r.revision, r.external_id,
		r.name, r.address, r.default_branch, r.created_at, r.updated_at,
		i.id, i.external_id, i.account_name, i.state, c.id, c.kind, c.address
		FROM repositories AS r
		JOIN forge_connections AS c ON c.id=r.forge_connection_id
		JOIN integrations AS g ON g.id=r.integration_id
		JOIN forge_installations AS i ON i.id=g.forge_installation_id
		WHERE r.forge_address=$1 AND r.external_id=$2`

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return forge.Repository{}, fmt.Errorf("reach the database: %w", err)
	}

	var (
		record           forge.Repository
		branch           sql.NullString
		created, updated database.Time
	)

	installation, connection := &record.Installation, &record.Connection

	err = querier.QueryRowContext(ctx, query, forgeAddress, externalID).Scan(
		&record.ID, &record.ProjectID, &record.IntegrationID, &record.Revision, &record.ExternalID,
		&record.Name, &record.Address, &branch, &created, &updated,
		&installation.ID, &installation.ExternalID, &installation.Account, &installation.State,
		&connection.ID, &connection.Kind, &connection.Address,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return forge.Repository{}, forge.ErrRepositoryNotFound
	}

	if err != nil {
		return forge.Repository{}, fmt.Errorf("read repository: %w", err)
	}

	record.DefaultBranch = branch.String
	record.CreatedAt, record.UpdatedAt = created.Time, updated.Time
	installation.ConnectionID = connection.ID

	err = errors.Join(
		s.publicID(forge.RepositoryKind, &record.ID),
		s.publicID(history.Project, &record.ProjectID),
		s.publicID(forge.IntegrationKind, &record.IntegrationID),
		s.publicID(forge.InstallationKind, &installation.ID),
		s.publicID(forge.ConnectionKind, &installation.ConnectionID),
		s.publicID(forge.ConnectionKind, &connection.ID),
	)
	if err != nil {
		return forge.Repository{}, fmt.Errorf("read repository: %w", err)
	}

	return record, nil
}
