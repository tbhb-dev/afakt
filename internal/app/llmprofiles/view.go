// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmprofiles

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Get returns the profile, and loads its secret unless memory has it. The call can
// wait for a person at a prompt. A failed load is a state of the profile, and no
// error.
func (s *Service) Get(
	ctx context.Context, projectID string, key llmprofile.Lookup,
) (llmprofile.View, error) {
	record, _, err := s.load(ctx, projectID, key)

	reason := err
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		// Only this caller stopped waiting. The load goes on, and can still succeed.
		reason = secret.ErrSecretStoreUnavailable
	}

	view, known := viewAfter(record, reason)
	if !known || record.Profile.ID == "" { // Without an ID, the profile itself wasn't read.
		return llmprofile.View{}, fmt.Errorf("get LLM profile: %w", err)
	}

	return s.withRefusal(view), nil
}

// List returns the project's profiles, newest first. An empty secretID means all.
// It loads no secret, so it never waits for a person.
func (s *Service) List(
	ctx context.Context, projectID, secretID string,
) ([]llmprofile.View, error) {
	records, err := s.profiles.ListLLMProfiles(ctx, projectID, secretID)
	if err != nil {
		return nil, fmt.Errorf("list LLM profiles: %w", err)
	}

	views := make([]llmprofile.View, 0, len(records))
	for _, record := range records {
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
func (s *Service) view(record llmprofile.Record) llmprofile.View {
	view, _ := viewAfter(record, record.CheckSecret())
	if view.State == llmprofile.StateReady &&
		!s.memory.has(loadKey{record.Profile.SecretID, record.SecretVersion}) {
		view.State = llmprofile.StateNotLoaded
	}

	return s.withRefusal(view)
}

// withRefusal adds the reason if the provider refused a secret that's still in use.
func (s *Service) withRefusal(view llmprofile.View) llmprofile.View {
	record := view.Record
	if view.Reason == "" &&
		s.memory.wasRefused(loadKey{record.Profile.SecretID, record.SecretVersion}) {
		view.Reason = llmprofile.ReasonSecretRefused
	}

	return view
}

// viewAfter returns the view of a profile after a load that ended with err. It
// reports false for an error that isn't a state.
//
//nolint:cyclop // One case for each error that's a state.
func viewAfter(record llmprofile.Record, err error) (llmprofile.View, bool) {
	view := llmprofile.View{Record: record, State: llmprofile.StateUnavailable, Reason: ""}

	switch {
	case err == nil:
		view.State = llmprofile.StateReady
	case errors.Is(err, llmprofile.ErrSecretDeleted):
		view.State, view.Reason = llmprofile.StateSecretDeleted, llmprofile.ReasonSecretDeleted
	case errors.Is(err, llmprofile.ErrSecretNeedsRotation):
		view.State = llmprofile.StateNeedsRotation
		view.Reason = llmprofile.ReasonSecretNeedsRotation
	case errors.Is(err, llmprofile.ErrSecretMissing):
		view.State, view.Reason = llmprofile.StateNeedsRotation, llmprofile.ReasonSecretMissing
	case errors.Is(err, secrets.ErrAuditUnavailable):
		view.Reason = llmprofile.ReasonAuditUnavailable
	case errors.Is(err, secret.ErrSecretStoreLocked):
		view.Reason = llmprofile.ReasonSecretStoreLocked
	case errors.Is(err, secret.ErrSecretStoreUnanswered):
		view.Reason = llmprofile.ReasonSecretStoreUnanswered
	case errors.Is(err, secret.ErrSecretStoreDenied):
		view.Reason = llmprofile.ReasonSecretStoreDenied
	case errors.Is(err, secret.ErrSecretStoreUnavailable),
		errors.Is(err, ownership.ErrServerLockLost):
		view.Reason = llmprofile.ReasonSecretStoreUnavailable
	default:
		return view, false
	}

	return view, true
}
