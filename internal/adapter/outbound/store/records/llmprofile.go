// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Reads join the secret, so that one query answers a model request.
const llmProfileQuery = `SELECT p.id, p.project_id, p.provider, p.name, p.secret_id, p.revision,
	p.created_at, p.updated_at, s.name, s.state, s.version
	FROM llm_profiles p JOIN secrets s ON s.id=p.secret_id WHERE p.project_id=$1`

// InsertLLMProfile creates a profile with revision one. The domain supplies the ID.
func (s Store) InsertLLMProfile(ctx context.Context, profile llmprofile.Profile) error {
	key, keyErr := s.database.ID("llm_profile", profile.ID)
	project, projectErr := s.database.ID("project", profile.ProjectID)
	secretKey, secretErr := s.database.ID("secret", profile.SecretID)

	err := errors.Join(keyErr, projectErr, secretErr)
	if err != nil {
		return fmt.Errorf("prepare LLM profile: %w", err)
	}

	const query = `INSERT INTO llm_profiles (id, project_id, provider, name, secret_id)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (project_id, provider, name) DO NOTHING RETURNING id`

	row := s.database.DB.QueryRowContext(ctx, query,
		key, project, profile.Ref.Provider, profile.Ref.Name, secretKey)

	return dialect.WriteOne(row, llmprofile.ErrExists)
}

// ReadLLMProfile reads a project's profile by ID or by Ref.
func (s Store) ReadLLMProfile(
	ctx context.Context, projectID string, key llmprofile.Lookup,
) (llmprofile.Record, error) {
	project, err := s.database.ID("project", projectID)
	if err != nil {
		return llmprofile.Record{}, err
	}

	query := llmProfileQuery + " AND p.provider=$2 AND p.name=$3"
	values := []any{project, key.Ref.Provider, key.Ref.Name}

	if key.ID != "" {
		identifier, err := s.database.ID("llm_profile", key.ID)
		if err != nil {
			return llmprofile.Record{}, err
		}

		query, values = llmProfileQuery+" AND p.id=$2", []any{project, identifier}
	}

	return s.scanLLMProfile(s.database.DB.QueryRowContext(ctx, query, values...))
}

// ListLLMProfiles returns a project's profiles, newest first: IDs sort by time.
func (s Store) ListLLMProfiles(
	ctx context.Context, projectID, secretID string,
) ([]llmprofile.Record, error) {
	project, err := s.database.ID("project", projectID)
	if err != nil {
		return nil, err
	}

	query, values := llmProfileQuery, []any{project}

	if secretID != "" {
		secretKey, err := s.database.ID("secret", secretID)
		if err != nil {
			return nil, err
		}

		query, values = query+" AND p.secret_id=$2", append(values, secretKey)
	}

	rows, err := s.database.DB.QueryContext(ctx, query+" ORDER BY p.id DESC", values...)
	if err != nil {
		return nil, fmt.Errorf("list LLM profiles: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var records []llmprofile.Record

	for rows.Next() {
		record, err := s.scanLLMProfile(rows)
		if err != nil {
			return nil, err
		}

		records = append(records, record)
	}

	return records, errors.Join(rows.Err())
}

func (s Store) scanLLMProfile(
	row interface{ Scan(dest ...any) error },
) (llmprofile.Record, error) {
	var (
		record                       llmprofile.Record
		key, project, secretKey      string
		created, updated             dialect.Time
		keyErr, projectErr, otherErr error
	)

	profile := &record.Profile

	err := row.Scan(&key, &project, &profile.Ref.Provider, &profile.Ref.Name, &secretKey,
		&profile.Revision, &created, &updated,
		&record.SecretName, &record.SecretState, &record.SecretVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return record, llmprofile.ErrNotFound
	}

	if err != nil {
		return record, fmt.Errorf("read LLM profile: %w: %w", secret.ErrDatabaseUnavailable, err)
	}

	profile.ID, keyErr = s.database.PublicID("llm_profile", key)
	profile.ProjectID, projectErr = s.database.PublicID("project", project)
	profile.SecretID, otherErr = s.database.PublicID("secret", secretKey)
	profile.CreatedAt, profile.UpdatedAt = created.Time, updated.Time

	return record, errors.Join(keyErr, projectErr, otherErr)
}

// UpdateLLMProfileSecret points the profile to another secret, if revision is current.
func (s Store) UpdateLLMProfileSecret(
	ctx context.Context, identifier string, revision uint64, secretID string,
) error {
	key, keyErr := s.database.ID("llm_profile", identifier)
	secretKey, secretErr := s.database.ID("secret", secretID)

	err := errors.Join(keyErr, secretErr)
	if err != nil {
		return fmt.Errorf("prepare LLM profile: %w", err)
	}

	query := "UPDATE llm_profiles SET secret_id=$1, revision=revision+1, updated_at=" + s.database.Now() +
		" WHERE id=$2 AND revision=$3 RETURNING id"

	return dialect.WriteOne(
		s.database.DB.QueryRowContext(ctx, query, secretKey, key, revision),
		llmprofile.ErrStale,
	)
}

// DeleteLLMProfile removes the profile, if revision is current.
func (s Store) DeleteLLMProfile(ctx context.Context, identifier string, revision uint64) error {
	key, err := s.database.ID("llm_profile", identifier)
	if err != nil {
		return err
	}

	const query = "DELETE FROM llm_profiles WHERE id=$1 AND revision=$2 RETURNING id"

	return dialect.WriteOne(
		s.database.DB.QueryRowContext(ctx, query, key, revision),
		llmprofile.ErrStale,
	)
}
