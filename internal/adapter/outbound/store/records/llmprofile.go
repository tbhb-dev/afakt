// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Reads join the secret, so that one query answers a model request.
func (s Store) llmProfileQuery() string {
	return `SELECT p.id, p.project_id, p.provider, p.name, p.secret_id, p.revision,
		p.created_at, p.updated_at, s.name,
		CASE WHEN s.state='ready' AND s.expiry='exact' AND s.expires_at<=` + s.now() + `
			THEN 'needs-rotation' ELSE s.state END, s.version
		FROM llm_profiles p JOIN secrets s ON s.id=p.secret_id WHERE p.project_id=$1`
}

// InsertLLMProfile creates a profile with revision one. The domain supplies the ID.
func (s Store) InsertLLMProfile(ctx context.Context, profile llmprofile.Profile) error {
	key, keyErr := s.databaseID("llm_profile", profile.ID)
	project, projectErr := s.databaseID("project", profile.ProjectID)
	secretKey, secretErr := s.databaseID("secret", profile.SecretID)

	err := errors.Join(keyErr, projectErr, secretErr)
	if err != nil {
		return fmt.Errorf("prepare LLM profile: %w", err)
	}

	const query = `INSERT INTO llm_profiles (id, project_id, provider, name, secret_id)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (project_id, provider, name) DO NOTHING RETURNING id`

	row := s.db.QueryRowContext(ctx, query,
		key, project, profile.Ref.Provider, profile.Ref.Name, secretKey)

	return writeOne(row, llmprofile.ErrExists)
}

// ReadLLMProfile reads a project's profile by ID or by Ref.
func (s Store) ReadLLMProfile(
	ctx context.Context, projectID string, key llmprofile.Lookup,
) (llmprofile.Record, error) {
	project, err := s.databaseID("project", projectID)
	if err != nil {
		return llmprofile.Record{}, err
	}

	base := s.llmProfileQuery()
	query := base + " AND p.provider=$2 AND p.name=$3"
	values := []any{project, key.Ref.Provider, key.Ref.Name}

	if key.ID != "" {
		identifier, err := s.databaseID("llm_profile", key.ID)
		if err != nil {
			return llmprofile.Record{}, err
		}

		query, values = base+" AND p.id=$2", []any{project, identifier}
	}

	return s.scanLLMProfile(s.db.QueryRowContext(ctx, query, values...))
}

// ListLLMProfiles returns a project's profiles, newest first: IDs sort by time.
func (s Store) ListLLMProfiles(
	ctx context.Context, projectID, secretID string,
) ([]llmprofile.Record, error) {
	project, err := s.databaseID("project", projectID)
	if err != nil {
		return nil, err
	}

	query, values := s.llmProfileQuery(), []any{project}

	if secretID != "" {
		secretKey, err := s.databaseID("secret", secretID)
		if err != nil {
			return nil, err
		}

		query, values = query+" AND p.secret_id=$2", append(values, secretKey)
	}

	rows, err := s.db.QueryContext(ctx, query+" ORDER BY p.id DESC", values...)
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
		created, updated             storedTime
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

	profile.ID, keyErr = s.publicID("llm_profile", key)
	profile.ProjectID, projectErr = s.publicID("project", project)
	profile.SecretID, otherErr = s.publicID("secret", secretKey)
	profile.CreatedAt, profile.UpdatedAt = created.Time, updated.Time

	return record, errors.Join(keyErr, projectErr, otherErr)
}

// UpdateLLMProfileSecret points the profile to another secret, if revision is current.
func (s Store) UpdateLLMProfileSecret(
	ctx context.Context, identifier string, revision uint64, secretID string,
) error {
	key, keyErr := s.databaseID("llm_profile", identifier)
	secretKey, secretErr := s.databaseID("secret", secretID)

	err := errors.Join(keyErr, secretErr)
	if err != nil {
		return fmt.Errorf("prepare LLM profile: %w", err)
	}

	// #nosec G202 -- Only fixed SQL fragments are joined.
	query := "UPDATE llm_profiles SET secret_id=$1, revision=revision+1, updated_at=" + s.now() +
		" WHERE id=$2 AND revision=$3 RETURNING id"

	return writeOne(s.db.QueryRowContext(ctx, query, secretKey, key, revision), llmprofile.ErrStale)
}

// DeleteLLMProfile removes the profile, if revision is current.
func (s Store) DeleteLLMProfile(ctx context.Context, identifier string, revision uint64) error {
	key, err := s.databaseID("llm_profile", identifier)
	if err != nil {
		return err
	}

	const query = "DELETE FROM llm_profiles WHERE id=$1 AND revision=$2 RETURNING id"

	return writeOne(s.db.QueryRowContext(ctx, query, key, revision), llmprofile.ErrStale)
}
