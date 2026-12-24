// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmprofiles owns the use cases of LLM profiles, and keeps the values of
// their secrets in memory.
package llmprofiles

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// SecretReader reads secret metadata records without touching secret values.
type SecretReader interface {
	ReadSecret(ctx context.Context, id string) (secret.Secret, error)
}

// Service manages LLM profiles. Only Resolve reads secret values.
type Service struct {
	profiles port.LLMProfileStore
	records  SecretReader
	granter  SecretGranter
	memory   *cache
}

// New returns a service with no values in memory yet.
func New(profiles port.LLMProfileStore, records SecretReader, granter SecretGranter) *Service {
	return &Service{profiles: profiles, records: records, granter: granter, memory: newCache()}
}

// Create validates provider, name, and secret, then stores and returns the profile view.
func (s *Service) Create(
	ctx context.Context, projectID, provider, name, secretID string,
) (llmprofile.View, error) {
	parsedProvider, err := llmprofile.ParseProvider(provider)
	if err != nil {
		return llmprofile.View{}, fmt.Errorf("create LLM profile: %w", err)
	}

	err = llmprofile.CheckName(name)
	if err != nil {
		return llmprofile.View{}, fmt.Errorf("create LLM profile: %w", err)
	}

	err = s.checkSecret(ctx, projectID, parsedProvider, secretID)
	if err != nil {
		return llmprofile.View{}, fmt.Errorf("create LLM profile: %w", err)
	}

	var profile llmprofile.Profile

	profile.ID, profile.ProjectID = llmprofile.NewID(time.Now()), projectID
	profile.Ref = llmprofile.Ref{Provider: parsedProvider, Name: name}
	profile.SecretID, profile.Revision = secretID, 1

	err = s.profiles.InsertLLMProfile(ctx, profile)
	if err != nil {
		return llmprofile.View{}, fmt.Errorf("create LLM profile: %w", err)
	}

	return s.readView(ctx, projectID, profile.ID, "read created LLM profile")
}

// Update points the profile to another secret if its ID and revision still match.
func (s *Service) Update(
	ctx context.Context, projectID string, key llmprofile.Lookup,
	profileID string, revision uint64, secretID string,
) (llmprofile.View, error) {
	current, err := s.readExpected(ctx, projectID, key, profileID, revision)
	if err != nil {
		return llmprofile.View{}, fmt.Errorf("update LLM profile: %w", err)
	}

	err = s.checkSecret(ctx, projectID, current.Profile.Ref.Provider, secretID)
	if err != nil {
		return llmprofile.View{}, fmt.Errorf("update LLM profile: %w", err)
	}

	err = s.profiles.UpdateLLMProfileSecret(ctx, profileID, revision, secretID)
	if err != nil {
		return llmprofile.View{}, fmt.Errorf("update LLM profile: %w", err)
	}

	return s.readView(ctx, projectID, profileID, "read updated LLM profile")
}

// Delete removes the profile if its ID and revision still match.
func (s *Service) Delete(
	ctx context.Context, projectID string, key llmprofile.Lookup, profileID string, revision uint64,
) error {
	_, err := s.readExpected(ctx, projectID, key, profileID, revision)
	if err != nil {
		return fmt.Errorf("delete LLM profile: %w", err)
	}

	err = s.profiles.DeleteLLMProfile(ctx, profileID, revision)
	if err != nil {
		return fmt.Errorf("delete LLM profile: %w", err)
	}

	return nil
}

func (s *Service) readView(
	ctx context.Context, projectID, profileID, label string,
) (llmprofile.View, error) {
	var key llmprofile.Lookup

	key.ID = profileID

	record, err := s.profiles.ReadLLMProfile(ctx, projectID, key)
	if err != nil {
		return llmprofile.View{}, fmt.Errorf("%s: %w", label, err)
	}

	view := viewFromRecord(record)
	if view.State == llmprofile.StateNotLoaded &&
		s.memory.has(loadKey{record.Profile.SecretID, record.SecretVersion}) {
		view.State = llmprofile.StateReady
	}

	return view, nil
}

func (s *Service) readExpected(
	ctx context.Context, projectID string, key llmprofile.Lookup, profileID string, revision uint64,
) (llmprofile.Record, error) {
	current, err := s.profiles.ReadLLMProfile(ctx, projectID, key)
	if err != nil {
		return llmprofile.Record{}, fmt.Errorf("read LLM profile: %w", err)
	}

	if current.Profile.ID != profileID || current.Profile.Revision != revision {
		return llmprofile.Record{}, llmprofile.ErrStale
	}

	return current, nil
}

func (s *Service) checkSecret(
	ctx context.Context, projectID string, provider llmprofile.Provider, secretID string,
) error {
	record, err := s.records.ReadSecret(ctx, secretID)
	if err != nil {
		return fmt.Errorf("read secret: %w", err)
	}

	if record.State == secret.Deleted || record.ProjectID != projectID {
		return secret.ErrNotFound
	}

	if record.Type != provider.SecretType() {
		return llmprofile.ErrSecretTypeMismatch
	}

	return nil
}

func viewFromRecord(record llmprofile.Record) llmprofile.View {
	view := llmprofile.View{Record: record, State: llmprofile.StateNotLoaded, Reason: ""}
	err := record.CheckSecret()

	switch {
	case errors.Is(err, llmprofile.ErrSecretDeleted):
		view.State, view.Reason = llmprofile.StateSecretDeleted, llmprofile.ReasonSecretDeleted
	case errors.Is(err, llmprofile.ErrSecretNeedsRotation):
		view.State = llmprofile.StateNeedsRotation
		view.Reason = llmprofile.ReasonSecretNeedsRotation
	case err != nil:
		view.State, view.Reason = llmprofile.StateNeedsRotation, llmprofile.ReasonSecretMissing
	}

	return view
}
