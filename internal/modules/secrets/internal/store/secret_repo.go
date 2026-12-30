// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const recordColumns = `id, project_id, name, type, state, state_reason, version, revision,
	expires_at, expiry, created_at, rotated_at`

// InsertSecret creates a record with revision one. The caller supplies the ID.
func (s Store) InsertSecret(ctx context.Context, record secrets.Secret) error {
	key, keyErr := s.db.ID("secret", record.ID)
	project, projectErr := s.db.ID("project", record.ProjectID)

	err := errors.Join(keyErr, projectErr)
	if err != nil {
		return fmt.Errorf("prepare secret: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("insert secret: %w", err)
	}

	const query = `INSERT INTO secrets
		(id, project_id, name, type, state, version, expires_at, expiry)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (project_id, name) WHERE state <> 'deleted' DO NOTHING RETURNING id`

	values := []any{
		key, project, record.Name, record.Type, record.State, record.Version,
		s.db.TimeValue(record.ExpiresAt), record.Expiry,
	}

	return database.WriteOne(querier.QueryRowContext(ctx, query, values...), secrets.ErrNameTaken)
}

// ReadSecret reads a record, deleted or not.
func (s Store) ReadSecret(ctx context.Context, identifier string) (secrets.Secret, error) {
	key, err := s.db.ID("secret", identifier)
	if err != nil {
		return secrets.Secret{}, err
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("read secret: %w", err)
	}

	const query = "SELECT " + recordColumns + " FROM secrets WHERE id=$1"

	return s.scanSecret(querier.QueryRowContext(ctx, query, key))
}

// GetSecretsByIDs reads existing records, including deleted records, in one query.
func (s Store) GetSecretsByIDs(
	ctx context.Context, identifiers []string,
) (map[string]secrets.Secret, error) {
	records := make(map[string]secrets.Secret, len(identifiers))
	if len(identifiers) == 0 {
		return records, nil
	}

	values := make([]any, 0, len(identifiers))
	placeholders := make([]string, 0, len(identifiers))
	seen := make(map[string]struct{}, len(identifiers))

	for _, identifier := range identifiers {
		if _, ok := seen[identifier]; ok {
			continue
		}

		key, err := s.db.ID("secret", identifier)
		if err != nil {
			return nil, err
		}

		seen[identifier] = struct{}{}

		values = append(values, key)

		placeholders = append(placeholders, fmt.Sprintf("$%d", len(values)))
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("get secrets by IDs: %w", err)
	}

	query := "SELECT " + recordColumns + " FROM secrets WHERE id IN (" +
		strings.Join(placeholders, ",") + ")"

	rows, err := querier.QueryContext(ctx, query, values...)
	if err != nil {
		return nil, fmt.Errorf("get secrets by IDs: %w", err)
	}

	defer func() { _ = rows.Close() }()

	for rows.Next() {
		record, err := s.scanSecret(rows)
		if err != nil {
			return nil, err
		}

		records[record.ID] = record
	}

	return records, errors.Join(rows.Err())
}

// ListSecrets returns the records that aren't deleted, sorted by the bytes of their names.
func (s Store) ListSecrets(ctx context.Context) ([]secrets.Secret, error) {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}

	const query = "SELECT " + recordColumns + " FROM secrets WHERE state<>'deleted'"

	rows, err := querier.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var records []secrets.Secret

	for rows.Next() {
		record, err := s.scanSecret(rows)
		if err != nil {
			return nil, err
		}

		records = append(records, record)
	}

	slices.SortFunc(records, func(a, b secrets.Secret) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})

	return records, errors.Join(rows.Err())
}

// MoveSecretVersion records a new value, if from is still the current version.
func (s Store) MoveSecretVersion(
	ctx context.Context, identifier string, from uint64, value secrets.Value,
) error {
	if value.Version <= from || (value.State != secrets.Ready && value.State != secrets.Unchecked) {
		return secrets.ErrTransition
	}

	query := `UPDATE secrets SET revision=revision+1, state=$2, state_reason=NULL, version=$3,
		expires_at=$4, expiry=$5, rotated_at=` + s.db.Now() + `, updated_at=` + s.db.Now() + `
		WHERE id=$1 AND version=$6 AND state<>'deleted' RETURNING id`
	values := []any{
		value.State,
		value.Version,
		s.db.TimeValue(value.ExpiresAt),
		value.Expiry,
		from,
	}

	return s.changeSecret(ctx, identifier, query, values...)
}

// SetSecretState applies a transition to the revision that the caller read.
func (s Store) SetSecretState(
	ctx context.Context, read secrets.Secret, next secrets.State, reason string,
) error {
	err := domain.CheckTransition(read.State, next)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	query := `UPDATE secrets SET revision=revision+1, state=$2, state_reason=$3,
		updated_at=` + s.db.Now() + ` WHERE id=$1 AND revision=$4 RETURNING id`

	return s.changeSecret(ctx, read.ID, query, next, database.Optional(reason), read.Revision)
}

func (s Store) scanSecret(row interface{ Scan(dest ...any) error }) (secrets.Secret, error) {
	var (
		record                    secrets.Secret
		key, project              string
		reason                    sql.NullString
		expires, created, rotated database.Time
	)

	err := row.Scan(&key, &project, &record.Name, &record.Type, &record.State, &reason,
		&record.Version, &record.Revision, &expires, &record.Expiry, &created, &rotated)
	if errors.Is(err, sql.ErrNoRows) {
		return record, secrets.ErrNotFound
	}

	if err != nil {
		return record, fmt.Errorf("read secret: %w: %w", secrets.ErrDatabaseUnavailable, err)
	}

	var parsedErr error

	record.ID, err = s.db.PublicID("secret", key)
	record.ProjectID, parsedErr = s.db.PublicID("project", project)
	record.StateReason = reason.String
	record.ExpiresAt, record.CreatedAt, record.RotatedAt = expires.Time, created.Time, rotated.Time

	return record, errors.Join(err, parsedErr)
}

// changeSecret runs query, which updates one row and returns its ID. The row's key is the
// first parameter of query.
func (s Store) changeSecret(ctx context.Context, identifier, query string, values ...any) error {
	key, err := s.db.ID("secret", identifier)
	if err != nil {
		return err
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("change secret: %w", err)
	}

	row := querier.QueryRowContext(ctx, query, append([]any{key}, values...)...)

	return database.WriteOne(row, secrets.ErrStale)
}
