// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

// Get returns the profile, and loads its secret unless memory has it. The call can
// wait for a person at a prompt. A failed load is a state of the profile, and no
// error.
func (s *Service) Get(
	ctx context.Context, projectID string, key models.Lookup,
) (models.View, error) {
	record, _, err := s.load(ctx, projectID, key)

	reason := err
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		// Only this caller stopped waiting. The load goes on, and can still succeed.
		reason = secrets.ErrSecretStoreUnavailable
	}

	view, known := viewAfter(record, reason)
	if !known || record.Profile.ID == "" { // Without an ID, the profile itself wasn't read.
		return models.View{}, fmt.Errorf("get LLM profile: %w", err)
	}

	return s.withRefusal(view), nil
}

// List returns the project's profiles, newest first. An empty secretID means all.
// It loads no secret, so it never waits for a person.
func (s *Service) List(
	ctx context.Context, projectID, secretID string,
) ([]models.View, error) {
	profiles, err := s.profiles.ListLLMProfiles(ctx, projectID, secretID)
	if err != nil {
		return nil, fmt.Errorf("list LLM profiles: %w", err)
	}

	ids := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		ids = append(ids, profile.SecretID)
	}

	secretsByID, err := s.records.GetSecretsByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list LLM profiles: read secrets: %w", err)
	}

	views := make([]models.View, 0, len(profiles))
	for _, profile := range profiles {
		secret, ok := secretsByID[profile.SecretID]
		if !ok {
			return nil, fmt.Errorf(
				"list LLM profiles: read the profile's secret: %w", secrets.ErrNotFound,
			)
		}

		record := models.Record{
			Profile: profile, SecretName: secret.Name, SecretState: secret.State,
			SecretVersion: secret.Version,
		}

		views = append(views, s.view(record))
	}

	return views, nil
}

// EvictSecret removes a secret's value from memory, also if it's still loading.
func (s *Service) EvictSecret(secretID string) { s.memory.drop(secretID) }

// NoteAnswer keeps for the profiles' states whether the provider refused this version
// of the secret. The state itself stays, because a guest can provoke a refusal.
func (s *Service) NoteAnswer(secretID string, version uint64, refused bool) {
	s.memory.noteAnswer(loadKey{secretID, version}, refused)
}

// view tells the profile's state from its record and from memory alone.
func (s *Service) view(record models.Record) models.View {
	view, _ := viewAfter(record, record.CheckSecret())
	if view.State == models.StateReady &&
		!s.memory.has(loadKey{record.Profile.SecretID, record.SecretVersion}) {
		view.State = models.StateNotLoaded
	}

	return s.withRefusal(view)
}

// withRefusal adds the reason if the provider refused a secret that's still in use.
func (s *Service) withRefusal(view models.View) models.View {
	record := view.Record
	if view.Reason == "" &&
		s.memory.wasRefused(loadKey{record.Profile.SecretID, record.SecretVersion}) {
		view.Reason = models.ReasonSecretRefused
	}

	return view
}

// viewAfter returns the view of a profile after a load that ended with err. It
// reports false for an error that isn't a state.
//
//nolint:cyclop // One case for each error that's a state.
func viewAfter(record models.Record, err error) (models.View, bool) {
	view := models.View{Record: record, State: models.StateUnavailable, Reason: ""}

	switch {
	case err == nil:
		view.State = models.StateReady
	case errors.Is(err, models.ErrSecretDeleted):
		view.State, view.Reason = models.StateSecretDeleted, models.ReasonSecretDeleted
	case errors.Is(err, models.ErrSecretNeedsRotation):
		view.State = models.StateNeedsRotation
		view.Reason = models.ReasonSecretNeedsRotation
	case errors.Is(err, models.ErrSecretMissing):
		view.State, view.Reason = models.StateNeedsRotation, models.ReasonSecretMissing
	case errors.Is(err, secrets.ErrAuditUnavailable):
		view.Reason = models.ReasonAuditUnavailable
	case errors.Is(err, secrets.ErrSecretStoreLocked):
		view.Reason = models.ReasonSecretStoreLocked
	case errors.Is(err, secrets.ErrSecretStoreUnanswered):
		view.Reason = models.ReasonSecretStoreUnanswered
	case errors.Is(err, secrets.ErrSecretStoreDenied):
		view.Reason = models.ReasonSecretStoreDenied
	case errors.Is(err, secrets.ErrSecretStoreUnavailable),
		errors.Is(err, ownership.ErrServerLockLost):
		view.Reason = models.ReasonSecretStoreUnavailable
	default:
		return view, false
	}

	return view, true
}
