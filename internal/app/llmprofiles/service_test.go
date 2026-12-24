// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmprofiles //nolint:testpackage // TestViewStates calls unexported viewFromRecord before List/Get land.

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	testProject    = "project_01kc000000e008000000000001"
	otherProject   = "project_01kc000000e008000000000002"
	testProvider   = "claude-code"
	primaryProfile = "primary"
	altProfile     = "alt"
)

type memoryStore struct {
	port.SecretStore

	secrets  map[string]secret.Secret
	profiles map[string]llmprofile.Profile
	writeErr error
}

func newFixture(t *testing.T) (*memoryStore, *Service, string, string) {
	t.Helper()

	store := &memoryStore{nil, map[string]secret.Secret{}, map[string]llmprofile.Profile{}, nil}
	first := store.addSecret(testProject, "first", secret.ClaudeCodeOAuthToken, secret.Ready)
	second := store.addSecret(testProject, "second", secret.ClaudeCodeOAuthToken, secret.Ready)

	return store, New(store, store, nil), first, second
}

func (m *memoryStore) ReadSecret(_ context.Context, secretID string) (secret.Secret, error) {
	if rec, ok := m.secrets[secretID]; ok {
		return rec, nil
	}

	return secret.Secret{}, secret.ErrNotFound
}

func (m *memoryStore) InsertLLMProfile(_ context.Context, profile llmprofile.Profile) error {
	for _, existing := range m.profiles {
		if existing.ProjectID == profile.ProjectID && existing.Ref == profile.Ref {
			return llmprofile.ErrExists
		}
	}

	profile.Revision = 1
	m.profiles[profile.ID] = profile

	return nil
}

func (m *memoryStore) ReadLLMProfile(
	_ context.Context, projectID string, key llmprofile.Lookup,
) (llmprofile.Record, error) {
	for _, profile := range m.profiles {
		if profile.ProjectID == projectID &&
			(key.ID != "" && profile.ID == key.ID || key.ID == "" && profile.Ref == key.Ref) {
			sec := m.secrets[profile.SecretID]

			return llmprofile.Record{
				Profile:       profile,
				SecretName:    sec.Name,
				SecretState:   sec.State,
				SecretVersion: sec.Version,
			}, nil
		}
	}

	return llmprofile.Record{}, llmprofile.ErrNotFound
}

func (m *memoryStore) ListLLMProfiles(
	context.Context, string, string,
) ([]llmprofile.Record, error) {
	return nil, nil
}

func (m *memoryStore) UpdateLLMProfileSecret(
	_ context.Context, profileID string, revision uint64, secretID string,
) error {
	profile, err := m.require(profileID, revision)
	if err != nil {
		return err
	}

	profile.SecretID, profile.Revision = secretID, profile.Revision+1
	m.profiles[profileID] = profile

	return nil
}

func (m *memoryStore) DeleteLLMProfile(_ context.Context, profileID string, revision uint64) error {
	_, err := m.require(profileID, revision)
	if err != nil {
		return err
	}

	delete(m.profiles, profileID)

	return nil
}

func (m *memoryStore) addSecret(project, name string, typ secret.Type, state secret.State) string {
	var rec secret.Secret

	rec.ID, rec.ProjectID, rec.Name, rec.Type = secret.NewID(time.Now()), project, name, typ
	rec.Version, rec.State = 1, state
	m.secrets[rec.ID] = rec

	return rec.ID
}

func (m *memoryStore) require(profileID string, revision uint64) (llmprofile.Profile, error) {
	if m.writeErr != nil {
		return llmprofile.Profile{}, m.writeErr
	}

	profile, ok := m.profiles[profileID]
	if !ok || profile.Revision != revision {
		return llmprofile.Profile{}, llmprofile.ErrStale
	}

	return profile, nil
}

func badSecrets(store *memoryStore) []struct {
	name, id string
	want     error
} {
	tok := secret.ClaudeCodeOAuthToken
	wrong := store.addSecret(testProject, "app", secret.GitHubAppKey, secret.Ready)
	gone := store.addSecret(testProject, "old", tok, secret.Deleted)
	other := store.addSecret(otherProject, "theirs", tok, secret.Ready)

	return []struct {
		name, id string
		want     error
	}{
		{"wrong type", wrong, llmprofile.ErrSecretTypeMismatch},
		{"missing", "secret_missing", secret.ErrNotFound},
		{"deleted", gone, secret.ErrNotFound},
		{"other", other, secret.ErrNotFound},
	}
}

func wantErr(t *testing.T, label string, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Errorf("%s: error = %v, want %v", label, err, want)
	}
}

func mustCreate(t *testing.T, svc *Service, name, secID string) llmprofile.View {
	t.Helper()

	view, err := svc.Create(t.Context(), testProject, testProvider, name, secID)
	if err != nil {
		t.Fatalf("Create(%s) error = %v", name, err)
	}

	return view
}

func refKey(ref llmprofile.Ref) llmprofile.Lookup {
	var key llmprofile.Lookup

	key.Ref = ref

	return key
}

func TestCreateAndValidation(t *testing.T) {
	t.Parallel()

	store, svc, good, _ := newFixture(t)
	ctx := t.Context()

	view := mustCreate(t, svc, primaryProfile, good)
	if view.Record.Profile.Revision != 1 || view.Record.SecretName != "first" ||
		view.State != llmprofile.StateNotLoaded || view.Reason != "" {
		t.Fatalf("Create() = %+v", view)
	}

	for _, row := range badSecrets(store) {
		_, err := svc.Create(ctx, testProject, testProvider, altProfile, row.id)
		wantErr(t, "Create("+row.name+")", err, row.want)
	}

	_, err := svc.Create(ctx, testProject, "nope", altProfile, good)
	wantErr(t, "Create(unknown)", err, llmprofile.ErrUnknownProvider)
	_, err = svc.Create(ctx, testProject, testProvider, "Bad", good)
	wantErr(t, "Create(bad name)", err, llmprofile.ErrInvalidName)
	_, err = svc.Create(ctx, testProject, testProvider, primaryProfile, good)
	wantErr(t, "Create(duplicate)", err, llmprofile.ErrExists)
}

func TestViewStates(t *testing.T) {
	t.Parallel()

	for _, item := range []struct {
		state      secret.State
		wantState  llmprofile.State
		wantReason llmprofile.Reason
	}{
		{secret.Ready, llmprofile.StateNotLoaded, ""},
		{secret.Unchecked, llmprofile.StateNotLoaded, ""},
		{secret.Deleted, llmprofile.StateSecretDeleted, llmprofile.ReasonSecretDeleted},
		{
			secret.NeedsRotation,
			llmprofile.StateNeedsRotation, llmprofile.ReasonSecretNeedsRotation,
		},
		{secret.Missing, llmprofile.StateNeedsRotation, llmprofile.ReasonSecretMissing},
	} {
		var record llmprofile.Record

		record.SecretState = item.state

		got := viewFromRecord(record)
		if got.State != item.wantState || got.Reason != item.wantReason {
			t.Errorf("%s: (%s, %s), want (%s, %s)",
				item.state, got.State, got.Reason, item.wantState, item.wantReason)
		}
	}
}

func TestUpdateDeleteAndStale(t *testing.T) {
	t.Parallel()

	store, svc, first, second := newFixture(t)
	ctx := t.Context()
	orig := mustCreate(t, svc, primaryProfile, first)
	key, origID := refKey(orig.Record.Profile.Ref), orig.Record.Profile.ID

	for _, row := range badSecrets(store) {
		_, err := svc.Update(ctx, testProject, key, origID, 1, row.id)
		wantErr(t, "Update("+row.name+")", err, row.want)
	}

	updated, err := svc.Update(ctx, testProject, key, origID, 1, second)
	if err != nil || updated.Record.Profile.Revision != 2 ||
		updated.Record.Profile.SecretID != second {
		t.Fatalf("Update() = %+v, %v", updated, err)
	}

	_, err = svc.Update(ctx, testProject, key, origID, 1, first)
	wantErr(t, "Update(stale)", err, llmprofile.ErrStale)
	wantErr(t, "Delete(stale)", svc.Delete(ctx, testProject, key, origID, 1), llmprofile.ErrStale)

	store.writeErr = llmprofile.ErrStale

	_, err = svc.Update(ctx, testProject, key, origID, 2, first)
	wantErr(t, "Update(write)", err, llmprofile.ErrStale)
	wantErr(t, "Delete(write)", svc.Delete(ctx, testProject, key, origID, 2), llmprofile.ErrStale)

	store.writeErr = nil

	wantErr(t, "Delete(orig)", svc.Delete(ctx, testProject, key, origID, 2), nil)
	recreated := mustCreate(t, svc, primaryProfile, first)
	newID := recreated.Record.Profile.ID

	_, err = svc.Update(ctx, testProject, key, origID, 1, second)
	wantErr(t, "Update(recreated)", err, llmprofile.ErrStale)
	wantErr(t, "Delete(recreated)", svc.Delete(ctx, testProject, key, origID, 1),
		llmprofile.ErrStale)

	got := store.profiles[newID]
	if got.ID != newID || got.SecretID != first || got.Revision != 1 {
		t.Fatalf("recreated profile changed: %+v", got)
	}

	wantErr(t, "Delete(new)", svc.Delete(ctx, testProject, key, newID, 1), nil)
	wantErr(t, "Delete(missing)", svc.Delete(ctx, testProject, key, origID, 1),
		llmprofile.ErrNotFound)
}
