// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package projects

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/integration"
	"go.tbhb.dev/afakt/internal/domain/project"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// AddRepository adds a repository to a project, with the connection,
// installation, and integration that aren't there yet. Each new record has its
// history and event. A refused add leaves nothing.
func (s Store) AddRepository(
	ctx context.Context, projectID string,
	newRepository integration.NewRepository, now time.Time,
) (integration.Repository, error) {
	var repository integration.Repository

	wanted, err := newRepository.Normalize()
	if err != nil {
		return repository, fmt.Errorf("add repository: %w", err)
	}

	projectKey, err := s.database.ID(history.Project.IDPrefix(), projectID)
	if err != nil {
		return repository, project.ErrNotFound
	}

	// Neither database keeps more than microseconds.
	now = now.UTC().Truncate(time.Microsecond)

	err = s.database.Transaction(ctx, func(transaction *sql.Tx) error {
		err := s.lockProject(ctx, transaction, projectKey)
		if err != nil {
			return err
		}

		err = s.insertRepository(ctx, transaction, projectKey, wanted, now)
		if err != nil {
			return err
		}

		repository, err = s.readRepository(
			ctx,
			transaction,
			wanted.Installation.Forge.Address,
			wanted.ExternalID,
		)

		return err
	})
	if err != nil {
		return integration.Repository{}, err
	}

	return repository, nil
}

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

// lockProject makes the changes to one project take turns. On PostgreSQL, FOR
// UPDATE would also hold up every insert that refers to the project. SQLite's
// transaction has the database's only write lock already.
func (s Store) lockProject(ctx context.Context, transaction *sql.Tx, key string) error {
	query := "SELECT id FROM projects WHERE id=$1"
	if s.database.Postgres {
		query += " FOR NO KEY UPDATE"
	}

	return dialect.WriteOne(transaction.QueryRowContext(ctx, query, key), project.ErrNotFound)
}

// insertRepository adds the four records, always in this order, so that two
// adds don't wait for each other.
func (s Store) insertRepository(
	ctx context.Context, transaction *sql.Tx, projectKey string,
	wanted integration.NewRepository, now time.Time,
) error {
	projectID, err := s.database.PublicID(history.Project.IDPrefix(), projectKey)
	if err != nil {
		return fmt.Errorf("prepare repository: %w", err)
	}

	connection, installation, err := s.addInstallation(ctx, transaction, wanted.Installation, now)
	if err != nil {
		return err
	}

	integrated, err := s.add(ctx, transaction, record{
		change: firstRevision(integration.IntegrationKind, projectID, now,
			history.Field{Name: "forgeConnectionID", Value: connection.id},
			history.Field{Name: "forgeInstallationID", Value: installation.id}),
		insert: `INSERT INTO integrations
			(id, created_at, updated_at, project_id, forge_installation_id, forge_connection_id)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (project_id, forge_installation_id) DO NOTHING RETURNING id`,
		read:   "SELECT id FROM integrations WHERE project_id=$1 AND forge_installation_id=$2",
		unique: []any{projectKey, installation.key},
		values: []any{connection.key},
		found:  nil,
	})
	if err != nil {
		return err
	}

	var owner string

	repository, err := s.add(ctx, transaction, record{
		change: firstRevision(integration.RepositoryKind, projectID, now,
			history.Field{Name: "integrationID", Value: integrated.id},
			history.Field{Name: "externalID", Value: wanted.ExternalID},
			history.Field{Name: "name", Value: wanted.Name},
			history.Field{Name: "address", Value: wanted.Address}),
		insert: `INSERT INTO repositories (id, created_at, updated_at,
			forge_address, external_id, project_id, integration_id, forge_connection_id, name, address)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
			ON CONFLICT (forge_address, external_id) DO NOTHING RETURNING id`,
		read:   "SELECT id, project_id FROM repositories WHERE forge_address=$1 AND external_id=$2",
		unique: []any{wanted.Installation.Forge.Address, wanted.ExternalID},
		values: []any{projectKey, integrated.key, connection.key, wanted.Name, wanted.Address},
		found:  []any{&owner},
	})
	if err == nil && !repository.isNew {
		return integration.TakenError{SameProject: owner == projectKey}
	}

	return err
}

// addInstallation adds the connection and the installation, which belong to no
// project.
func (s Store) addInstallation(
	ctx context.Context, transaction *sql.Tx, wanted integration.Installation, now time.Time,
) (added, added, error) {
	var kind string

	forge := wanted.Forge

	connection, err := s.add(ctx, transaction, record{
		change: firstRevision(integration.ConnectionKind, "", now,
			history.Field{Name: "kind", Value: forge.Kind},
			history.Field{Name: "address", Value: forge.Address}),
		insert: `INSERT INTO forge_connections (id, created_at, updated_at, address, kind)
			VALUES ($1,$2,$3,$4,$5) ON CONFLICT (address) DO NOTHING RETURNING id`,
		read:   "SELECT id, kind FROM forge_connections WHERE address=$1",
		unique: []any{forge.Address},
		values: []any{forge.Kind},
		found:  []any{&kind},
	})
	if err == nil && !connection.isNew && kind != forge.Kind {
		err = fmt.Errorf("%w: forge kind", integration.ErrInvalid)
	}

	if err != nil {
		return added{}, added{}, err
	}

	installation, err := s.add(ctx, transaction, record{
		change: firstRevision(integration.InstallationKind, "", now,
			history.Field{Name: "forgeConnectionID", Value: connection.id},
			history.Field{Name: "externalID", Value: wanted.ExternalID},
			history.Field{Name: "accountName", Value: wanted.Account}),
		insert: `INSERT INTO forge_installations
			(id, created_at, updated_at, forge_connection_id, external_id, account_name)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (forge_connection_id, external_id) DO NOTHING RETURNING id`,
		read:   "SELECT id FROM forge_installations WHERE forge_connection_id=$1 AND external_id=$2",
		unique: []any{connection.key, wanted.ExternalID},
		values: []any{wanted.Account},
		found:  nil,
	})

	return connection, installation, err
}

// firstRevision is the change that makes a record, by the operator.
func firstRevision(
	kind history.Kind, projectID string, now time.Time, fields ...history.Field,
) history.Change {
	var change history.Change

	change.Kind, change.RecordID = kind, integration.NewID(kind, now, idbytes.New())
	change.ProjectID, change.HappenedAt, change.Fields = projectID, now, fields
	change.Revision, change.Actor = 1, history.Actor{Kind: history.Operator, ID: ""}

	return change
}

// record is a record that an add makes unless one with its unique columns is
// there already. The insert's parameters are the ID, the two times, the unique
// columns and the other values.
type record struct {
	change         history.Change
	insert, read   string
	unique, values []any
	found          []any // Where the columns after the ID of read go.
}

// added is the record that's there after an add.
type added struct {
	id, key string // The public ID, and the one that the database keeps.
	isNew   bool
}

// add inserts a record, and gives a new one its history and event. For one that
// was there, it reads it in a new statement, which sees what another
// transaction has just committed.
func (s Store) add(ctx context.Context, transaction *sql.Tx, row record) (added, error) {
	var result added

	prefix := row.change.Kind.IDPrefix()

	key, err := s.database.ID(prefix, row.change.RecordID)
	if err != nil {
		return result, fmt.Errorf("prepare %s: %w", row.change.Kind, err)
	}

	at := s.database.TimeValue(row.change.HappenedAt)
	arguments := append(append([]any{key, at, at}, row.unique...), row.values...)

	err = transaction.QueryRowContext(ctx, row.insert, arguments...).Scan(&result.key)
	result.isNew = err == nil

	if errors.Is(err, sql.ErrNoRows) {
		err = transaction.QueryRowContext(ctx, row.read, row.unique...).
			Scan(append([]any{&result.key}, row.found...)...)
	}

	if err != nil {
		return result, fmt.Errorf("add %s: %w", row.change.Kind, err)
	}

	result.id, err = s.database.PublicID(prefix, result.key)
	if err != nil {
		return result, fmt.Errorf("add %s: %w", row.change.Kind, err)
	}

	if !result.isNew {
		return result, nil
	}

	return result, s.recordChange(ctx, transaction, row.change)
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
