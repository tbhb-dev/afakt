// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	//nolint:gosec // G101: these are column names.
	secretColumns = `id, project_id, name, type, state, state_reason, version, revision,
		expires_at, expiry, created_at, rotated_at`
	timeLayout = "2006-01-02T15:04:05.000000Z"
)

// InsertSecret creates a record with revision one. The domain supplies the ID.
func (s Store) InsertSecret(ctx context.Context, record secret.Secret) error {
	key, keyErr := s.databaseID("secret", record.ID)
	project, projectErr := s.databaseID("project", record.ProjectID)

	err := errors.Join(keyErr, projectErr)
	if err != nil {
		return fmt.Errorf("prepare secret: %w", err)
	}

	const query = `INSERT INTO secrets
		(id, project_id, name, type, state, version, expires_at, expiry)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (project_id, name) WHERE state <> 'deleted' DO NOTHING RETURNING id`

	values := []any{
		key, project, record.Name, record.Type, record.State, record.Version,
		s.timeValue(record.ExpiresAt), record.Expiry,
	}

	return writeOne(s.db.QueryRowContext(ctx, query, values...), secret.ErrNameTaken)
}

// ReadSecret reads a record, deleted or not.
func (s Store) ReadSecret(ctx context.Context, identifier string) (secret.Secret, error) {
	key, err := s.databaseID("secret", identifier)
	if err != nil {
		return secret.Secret{}, err
	}

	const query = "SELECT " + secretColumns + " FROM secrets WHERE id=$1"

	return s.scanSecret(s.db.QueryRowContext(ctx, query, key))
}

func (s Store) scanSecret(row interface{ Scan(dest ...any) error }) (secret.Secret, error) {
	var (
		record                    secret.Secret
		key, project              string
		reason                    sql.NullString
		expires, created, rotated storedTime
	)

	err := row.Scan(&key, &project, &record.Name, &record.Type, &record.State, &reason,
		&record.Version, &record.Revision, &expires, &record.Expiry, &created, &rotated)
	if errors.Is(err, sql.ErrNoRows) {
		return record, secret.ErrNotFound
	}

	if err != nil {
		return record, fmt.Errorf("read secret: %w: %w", port.ErrDatabaseUnavailable, err)
	}

	var parsedErr error

	record.ID, err = s.publicID("secret", key)
	record.ProjectID, parsedErr = s.publicID("project", project)
	record.StateReason = reason.String
	record.ExpiresAt, record.CreatedAt, record.RotatedAt = expires.Time, created.Time, rotated.Time

	return record, errors.Join(err, parsedErr)
}

// ListSecrets returns the records that aren't deleted, sorted by the bytes of their names.
func (s Store) ListSecrets(ctx context.Context) ([]secret.Secret, error) {
	// Without a collation, PostgreSQL sorts by the database's language.
	bytewise := map[bool]string{true: `"C"`, false: "BINARY"}[s.postgres]
	query := "SELECT " + secretColumns +
		" FROM secrets WHERE state<>'deleted' ORDER BY name COLLATE " + bytewise + ", id"

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var records []secret.Secret

	for rows.Next() {
		record, err := s.scanSecret(rows)
		if err != nil {
			return nil, err
		}

		records = append(records, record)
	}

	return records, errors.Join(rows.Err())
}

// MoveSecretVersion records a new value, if from is still the current version.
func (s Store) MoveSecretVersion(
	ctx context.Context, identifier string, from uint64, value secret.Value,
) error {
	if value.Version <= from || (value.State != secret.Ready && value.State != secret.Unchecked) {
		return secret.ErrTransition
	}

	change := `revision=revision+1, state=$2, state_reason=NULL, version=$3, expires_at=$4, expiry=$5,
		rotated_at=` + s.now() + `, updated_at=` + s.now() + `
		WHERE id=$1 AND version=$6 AND state<>'deleted'`
	values := []any{value.State, value.Version, s.timeValue(value.ExpiresAt), value.Expiry, from}

	return s.changeSecret(ctx, identifier, change, values...)
}

// SetSecretState applies a transition to the revision that the caller read.
func (s Store) SetSecretState(
	ctx context.Context, read secret.Secret, next secret.State, reason string,
) error {
	err := secret.CheckTransition(read.State, next)
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	change := `revision=revision+1, state=$2, state_reason=$3, updated_at=` + s.now() + ` WHERE id=$1 AND revision=$4`
	why := sql.NullString{String: reason, Valid: reason != ""}

	return s.changeSecret(ctx, read.ID, change, next, why, read.Revision)
}

// changeSecret updates one row, whose key is the first parameter of change.
func (s Store) changeSecret(ctx context.Context, identifier, change string, values ...any) error {
	key, err := s.databaseID("secret", identifier)
	if err != nil {
		return err
	}

	// #nosec G202 -- Only fixed SQL fragments are joined.
	query := "UPDATE secrets SET " + change + " RETURNING id"

	row := s.db.QueryRowContext(ctx, query, append([]any{key}, values...)...)

	return writeOne(row, secret.ErrStale)
}

// writeOne reads the ID that a write returns, and fails with none without one.
func writeOne(row *sql.Row, none error) error {
	var key string

	err := row.Scan(&key)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none
	case err != nil:
		return fmt.Errorf("write record: %w", err)
	default:
		return nil
	}
}

func (s Store) now() string {
	if s.postgres {
		return "now()"
	}

	return "strftime('%Y-%m-%dT%H:%M:%f000Z', 'now')"
}

// timeValue gives SQLite, which stores times as text, the form of its defaults.
func (s Store) timeValue(instant time.Time) any {
	switch {
	case instant.IsZero():
		return nil
	case s.postgres:
		return instant
	default:
		return instant.UTC().Format(timeLayout)
	}
}

// storedTime reads a time from either database. NULL reads as the zero time.
type storedTime struct{ time.Time }

// Scan implements sql.Scanner.
func (t *storedTime) Scan(value any) error {
	var err error

	switch value := value.(type) {
	case nil:
		t.Time = time.Time{}
	case time.Time:
		t.Time = value.UTC()
	case string:
		t.Time, err = time.Parse(timeLayout, value)
	default:
		err = fmt.Errorf("%w: %T", errTimeColumn, value)
	}

	return err
}

var errTimeColumn = errors.New("unexpected time column")
