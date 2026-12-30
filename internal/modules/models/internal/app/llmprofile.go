// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
)

// Store persists LLM profile records. A write with an old revision fails with
// models.ErrStale.
type Store interface {
	// InsertLLMProfile fails with models.ErrExists while the project has the same Ref.
	InsertLLMProfile(ctx context.Context, profile models.Profile) error
	ReadLLMProfile(
		ctx context.Context,
		projectID string,
		key models.Lookup,
	) (models.Profile, error)
	// ListLLMProfiles returns the newest first. An empty secretID means all.
	ListLLMProfiles(ctx context.Context, projectID, secretID string) ([]models.Profile, error)
	UpdateLLMProfileSecret(ctx context.Context, id string, revision uint64, secretID string) error
	DeleteLLMProfile(ctx context.Context, id string, revision uint64) error
}

// SecretReader is what secrets says about one secret: its record, with its state and
// version, and never its value. A deleted secret still has a record.
type SecretReader interface {
	ReadSecret(ctx context.Context, id string) (secrets.Secret, error)
	GetSecretsByIDs(ctx context.Context, ids []string) (map[string]secrets.Secret, error)
}

// Service manages LLM profiles. Only Get and Resolve read secret values.
type Service struct {
	profiles Store
	records  SecretReader
	granter  SecretGranter
	memory   *cache
}

// New returns a service with no values in memory yet.
func New(profiles Store, records SecretReader, granter SecretGranter) *Service {
	return &Service{profiles: profiles, records: records, granter: granter, memory: newCache()}
}

// Create validates provider, name, and secret, then stores and returns the profile view.
func (s *Service) Create(
	ctx context.Context, projectID, provider, name, secretID string,
) (models.View, error) {
	parsedProvider, err := models.ParseProvider(provider)
	if err != nil {
		return models.View{}, fmt.Errorf("create LLM profile: %w", err)
	}

	err = models.CheckName(name)
	if err != nil {
		return models.View{}, fmt.Errorf("create LLM profile: %w", err)
	}

	err = s.checkSecret(ctx, projectID, parsedProvider, secretID)
	if err != nil {
		return models.View{}, fmt.Errorf("create LLM profile: %w", err)
	}

	var profile models.Profile

	profile.ID, profile.ProjectID = models.NewID(time.Now(), idbytes.New()), projectID
	profile.Ref = models.Ref{Provider: parsedProvider, Name: name}
	profile.SecretID, profile.Revision = secretID, 1

	err = s.profiles.InsertLLMProfile(ctx, profile)
	if err != nil {
		return models.View{}, fmt.Errorf("create LLM profile: %w", err)
	}

	return s.readView(ctx, projectID, profile.ID, "read created LLM profile")
}

// Update points the profile to another secret if its ID and revision still match.
func (s *Service) Update(
	ctx context.Context, projectID string, key models.Lookup,
	profileID string, revision uint64, secretID string,
) (models.View, error) {
	current, err := s.readExpected(ctx, projectID, key, profileID, revision)
	if err != nil {
		return models.View{}, fmt.Errorf("update LLM profile: %w", err)
	}

	err = s.checkSecret(ctx, projectID, current.Ref.Provider, secretID)
	if err != nil {
		return models.View{}, fmt.Errorf("update LLM profile: %w", err)
	}

	err = s.profiles.UpdateLLMProfileSecret(ctx, profileID, revision, secretID)
	if err != nil {
		return models.View{}, fmt.Errorf("update LLM profile: %w", err)
	}

	return s.readView(ctx, projectID, profileID, "read updated LLM profile")
}

// Delete removes the profile if its ID and revision still match. The value of a
// secret that no other profile has also leaves memory.
func (s *Service) Delete(
	ctx context.Context, projectID string, key models.Lookup, profileID string, revision uint64,
) error {
	current, err := s.readExpected(ctx, projectID, key, profileID, revision)
	if err != nil {
		return fmt.Errorf("delete LLM profile: %w", err)
	}

	err = s.profiles.DeleteLLMProfile(ctx, profileID, revision)
	if err != nil {
		return fmt.Errorf("delete LLM profile: %w", err)
	}

	// The profile is gone, so a failed list is no error here. The secret then leaves
	// memory too, and loads again if another profile needs it.
	secretID := current.SecretID

	others, listErr := s.profiles.ListLLMProfiles(ctx, projectID, secretID)
	if listErr != nil || len(others) == 0 {
		s.EvictSecret(secretID)
	}

	return nil
}

func (s *Service) readView(
	ctx context.Context, projectID, profileID, label string,
) (models.View, error) {
	var key models.Lookup

	key.ID = profileID

	record, err := s.readRecord(ctx, projectID, key)
	if err != nil {
		return models.View{}, fmt.Errorf("%s: %w", label, err)
	}

	return s.view(record), nil
}

// readRecord reads a profile, and what secrets says about its secret.
func (s *Service) readRecord(
	ctx context.Context, projectID string, key models.Lookup,
) (models.Record, error) {
	profile, err := s.profiles.ReadLLMProfile(ctx, projectID, key)
	if err != nil {
		return models.Record{}, err
	}

	return s.record(ctx, profile)
}

// record pairs a profile with what secrets says about its secret.
func (s *Service) record(
	ctx context.Context, profile models.Profile,
) (models.Record, error) {
	found, err := s.records.ReadSecret(ctx, profile.SecretID)
	if err != nil {
		return models.Record{}, fmt.Errorf("read the profile's secret: %w", err)
	}

	return models.Record{
		Profile: profile, SecretName: found.Name, SecretState: found.State,
		SecretVersion: found.Version,
	}, nil
}

func (s *Service) readExpected(
	ctx context.Context, projectID string, key models.Lookup, profileID string, revision uint64,
) (models.Profile, error) {
	current, err := s.profiles.ReadLLMProfile(ctx, projectID, key)
	if err != nil {
		return models.Profile{}, fmt.Errorf("read LLM profile: %w", err)
	}

	if current.ID != profileID || current.Revision != revision {
		return models.Profile{}, models.ErrStale
	}

	return current, nil
}

func (s *Service) checkSecret(
	ctx context.Context, projectID string, provider models.Provider, secretID string,
) error {
	record, err := s.records.ReadSecret(ctx, secretID)
	if err != nil {
		return fmt.Errorf("read secret: %w", err)
	}

	if record.State == secrets.Deleted || record.ProjectID != projectID {
		return secrets.ErrNotFound
	}

	if record.Type != provider.SecretType() {
		return models.ErrSecretTypeMismatch
	}

	return nil
}
