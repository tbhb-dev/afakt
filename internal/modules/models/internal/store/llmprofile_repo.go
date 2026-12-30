// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const llmProfileQuery = `SELECT id, project_id, provider, name, secret_id, revision,
	created_at, updated_at FROM llm_profiles WHERE project_id=$1`

// InsertLLMProfile creates a profile with revision one. The caller supplies the ID.
func (s Store) InsertLLMProfile(ctx context.Context, profile models.Profile) error {
	key, keyErr := s.db.ID("llm_profile", profile.ID)
	project, projectErr := s.db.ID("project", profile.ProjectID)
	secretKey, secretErr := s.db.ID("secret", profile.SecretID)

	err := errors.Join(keyErr, projectErr, secretErr)
	if err != nil {
		return fmt.Errorf("prepare LLM profile: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("insert LLM profile: %w", err)
	}

	const query = `INSERT INTO llm_profiles (id, project_id, provider, name, secret_id)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (project_id, provider, name) DO NOTHING RETURNING id`

	row := querier.QueryRowContext(ctx, query,
		key, project, profile.Ref.Provider, profile.Ref.Name, secretKey)

	return database.WriteOne(row, models.ErrExists)
}

// ReadLLMProfile reads a project's profile by ID or by Ref.
func (s Store) ReadLLMProfile(
	ctx context.Context, projectID string, key models.Lookup,
) (models.Profile, error) {
	project, err := s.db.ID("project", projectID)
	if err != nil {
		return models.Profile{}, err
	}

	query := llmProfileQuery + " AND provider=$2 AND name=$3"
	values := []any{project, key.Ref.Provider, key.Ref.Name}

	if key.ID != "" {
		identifier, err := s.db.ID("llm_profile", key.ID)
		if err != nil {
			return models.Profile{}, err
		}

		query, values = llmProfileQuery+" AND id=$2", []any{project, identifier}
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return models.Profile{}, fmt.Errorf("read LLM profile: %w", err)
	}

	return s.scanLLMProfile(querier.QueryRowContext(ctx, query, values...))
}

// ListLLMProfiles returns a project's profiles, newest first: IDs sort by time.
func (s Store) ListLLMProfiles(
	ctx context.Context, projectID, secretID string,
) ([]models.Profile, error) {
	project, err := s.db.ID("project", projectID)
	if err != nil {
		return nil, err
	}

	query, values := llmProfileQuery, []any{project}

	if secretID != "" {
		secretKey, err := s.db.ID("secret", secretID)
		if err != nil {
			return nil, err
		}

		query, values = query+" AND secret_id=$2", append(values, secretKey)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("list LLM profiles: %w", err)
	}

	rows, err := querier.QueryContext(ctx, query+" ORDER BY id DESC", values...)
	if err != nil {
		return nil, fmt.Errorf("list LLM profiles: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var profiles []models.Profile

	for rows.Next() {
		profile, err := s.scanLLMProfile(rows)
		if err != nil {
			return nil, err
		}

		profiles = append(profiles, profile)
	}

	return profiles, errors.Join(rows.Err())
}

func (s Store) scanLLMProfile(
	row interface{ Scan(dest ...any) error },
) (models.Profile, error) {
	var (
		profile                       models.Profile
		key, project, secretKey       string
		created, updated              database.Time
		keyErr, projectErr, secretErr error
	)

	err := row.Scan(&key, &project, &profile.Ref.Provider, &profile.Ref.Name, &secretKey,
		&profile.Revision, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return profile, models.ErrNotFound
	}

	if err != nil {
		return profile, fmt.Errorf("read LLM profile: %w: %w", secrets.ErrDatabaseUnavailable, err)
	}

	profile.ID, keyErr = s.db.PublicID("llm_profile", key)
	profile.ProjectID, projectErr = s.db.PublicID("project", project)
	profile.SecretID, secretErr = s.db.PublicID("secret", secretKey)
	profile.CreatedAt, profile.UpdatedAt = created.Time, updated.Time

	return profile, errors.Join(keyErr, projectErr, secretErr)
}

// UpdateLLMProfileSecret points the profile to another secret, if revision is current.
func (s Store) UpdateLLMProfileSecret(
	ctx context.Context, identifier string, revision uint64, secretID string,
) error {
	key, keyErr := s.db.ID("llm_profile", identifier)
	secretKey, secretErr := s.db.ID("secret", secretID)

	err := errors.Join(keyErr, secretErr)
	if err != nil {
		return fmt.Errorf("prepare LLM profile: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("update LLM profile: %w", err)
	}

	query := "UPDATE llm_profiles SET secret_id=$1, revision=revision+1, updated_at=" + s.db.Now() +
		" WHERE id=$2 AND revision=$3 RETURNING id"

	return database.WriteOne(
		querier.QueryRowContext(ctx, query, secretKey, key, revision),
		models.ErrStale,
	)
}

// DeleteLLMProfile removes the profile, if revision is current.
func (s Store) DeleteLLMProfile(ctx context.Context, identifier string, revision uint64) error {
	key, err := s.db.ID("llm_profile", identifier)
	if err != nil {
		return err
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("delete LLM profile: %w", err)
	}

	const query = "DELETE FROM llm_profiles WHERE id=$1 AND revision=$2 RETURNING id"

	return database.WriteOne(
		querier.QueryRowContext(ctx, query, key, revision),
		models.ErrStale,
	)
}
