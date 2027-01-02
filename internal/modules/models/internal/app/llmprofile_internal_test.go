// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
)

const (
	testProject    = "project_01kc000000e008000000000001"
	otherProject   = "project_01kc000000e008000000000002"
	testProvider   = "claude-code"
	primaryProfile = "primary"
	altProfile     = "alt"
)

type memoryStore struct {
	secrets  map[string]secrets.Secret
	profiles map[string]models.Profile
	readErr  error
	listErr  error
	writeErr error

	secretErr     error // What a grant's read of a secret's record says.
	secretBatches int
}

// grantRecords are the secret records as the secrets service reads them for a grant.
type grantRecords struct{ *memoryStore }

func (g grantRecords) ReadSecret(ctx context.Context, secretID string) (secrets.Secret, error) {
	if g.secretErr != nil {
		return secrets.Secret{}, g.secretErr
	}

	return g.memoryStore.ReadSecret(ctx, secretID)
}

func (g grantRecords) GetSecretsByIDs(
	_ context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	g.secretBatches++
	found := make(map[string]secrets.Secret, len(ids))

	for _, id := range ids {
		if record, ok := g.secrets[id]; ok {
			found[id] = record
		}
	}

	return found, g.secretErr
}

func newFixture(t *testing.T) (*memoryStore, *Service, string, string) {
	t.Helper()

	store := new(memoryStore)
	store.secrets, store.profiles = map[string]secrets.Secret{}, map[string]models.Profile{}
	first := store.addSecret(testProject, "first", secrets.ClaudeCodeOAuthToken, secrets.Ready)
	second := store.addSecret(testProject, "second", secrets.ClaudeCodeOAuthToken, secrets.Ready)

	return store, New(store, store, nil), first, second
}

func (m *memoryStore) ReadSecret(_ context.Context, secretID string) (secrets.Secret, error) {
	if rec, ok := m.secrets[secretID]; ok {
		return rec, nil
	}

	return secrets.Secret{}, secrets.ErrNotFound
}

func (m *memoryStore) GetSecretsByIDs(
	_ context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	m.secretBatches++
	found := make(map[string]secrets.Secret, len(ids))

	for _, id := range ids {
		if record, ok := m.secrets[id]; ok {
			found[id] = record
		}
	}

	return found, m.secretErr
}

func (m *memoryStore) InsertLLMProfile(_ context.Context, profile models.Profile) error {
	for _, existing := range m.profiles {
		if existing.ProjectID == profile.ProjectID && existing.Ref == profile.Ref {
			return models.ErrExists
		}
	}

	profile.Revision = 1
	m.profiles[profile.ID] = profile

	return nil
}

func (m *memoryStore) ReadLLMProfile(
	_ context.Context, projectID string, key models.Lookup,
) (models.Profile, error) {
	if m.readErr != nil {
		return models.Profile{}, m.readErr
	}

	for _, profile := range m.profiles {
		if profile.ProjectID == projectID &&
			(key.ID != "" && profile.ID == key.ID || key.ID == "" && profile.Ref == key.Ref) {
			return profile, nil
		}
	}

	return models.Profile{}, models.ErrNotFound
}

func (m *memoryStore) ListLLMProfiles(
	_ context.Context, projectID, secretID string,
) ([]models.Profile, error) {
	var profiles []models.Profile

	for _, id := range slices.Backward(slices.Sorted(maps.Keys(m.profiles))) {
		profile := m.profiles[id]
		if profile.ProjectID == projectID && (secretID == "" || profile.SecretID == secretID) {
			profiles = append(profiles, profile)
		}
	}

	return profiles, m.listErr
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

func (m *memoryStore) addSecret(
	project, name string,
	typ secrets.Type,
	state secrets.State,
) string {
	var rec secrets.Secret

	rec.ID, rec.ProjectID, rec.Name, rec.Type = secrets.NewID(
		time.Now(),
		idbytes.New(),
	), project, name, typ
	rec.Version, rec.State = 1, state
	m.secrets[rec.ID] = rec

	return rec.ID
}

func (m *memoryStore) require(profileID string, revision uint64) (models.Profile, error) {
	if m.writeErr != nil {
		return models.Profile{}, m.writeErr
	}

	profile, ok := m.profiles[profileID]
	if !ok || profile.Revision != revision {
		return models.Profile{}, models.ErrStale
	}

	return profile, nil
}

func badSecrets(store *memoryStore) []struct {
	name, id string
	want     error
} {
	tok := secrets.ClaudeCodeOAuthToken
	wrong := store.addSecret(testProject, "app", secrets.GitHubPackagesToken, secrets.Ready)
	gone := store.addSecret(testProject, "old", tok, secrets.Deleted)
	other := store.addSecret(otherProject, "theirs", tok, secrets.Ready)

	return []struct {
		name, id string
		want     error
	}{
		{"wrong type", wrong, models.ErrSecretTypeMismatch},
		{"missing", "secret_missing", secrets.ErrNotFound},
		{"deleted", gone, secrets.ErrNotFound},
		{"other", other, secrets.ErrNotFound},
	}
}

func wantErr(t *testing.T, label string, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Errorf("%s: error = %v, want %v", label, err, want)
	}
}

func mustCreate(t *testing.T, svc *Service, name, secID string) models.View {
	t.Helper()

	view, err := svc.Create(t.Context(), testProject, testProvider, name, secID)
	if err != nil {
		t.Fatalf("Create(%s) error = %v", name, err)
	}

	return view
}

func refKey(ref models.Ref) models.Lookup {
	var key models.Lookup

	key.Ref = ref

	return key
}

func TestCreateAndValidation(t *testing.T) {
	t.Parallel()

	store, svc, good, _ := newFixture(t)
	ctx := t.Context()

	view := mustCreate(t, svc, primaryProfile, good)
	if view.Record.Profile.Revision != 1 || view.Record.SecretName != "first" ||
		view.State != models.StateNotLoaded || view.Reason != "" {
		t.Fatalf("Create() = %+v", view)
	}

	for _, row := range badSecrets(store) {
		_, err := svc.Create(ctx, testProject, testProvider, altProfile, row.id)
		wantErr(t, "Create("+row.name+")", err, row.want)
	}

	_, err := svc.Create(ctx, testProject, "nope", altProfile, good)
	wantErr(t, "Create(unknown)", err, models.ErrUnknownProvider)
	_, err = svc.Create(ctx, testProject, testProvider, "Bad", good)
	wantErr(t, "Create(bad name)", err, models.ErrInvalidName)
	_, err = svc.Create(ctx, testProject, testProvider, primaryProfile, good)
	wantErr(t, "Create(duplicate)", err, models.ErrExists)
}

// The ID and the revision of one profile never change or delete another one, even if
// they're right for a profile with another name.
func TestOtherProfileKeepsItsSecret(t *testing.T) {
	t.Parallel()

	store, svc, first, second := newFixture(t)
	key := refKey(mustCreate(t, svc, primaryProfile, first).Record.Profile.Ref)
	other := mustCreate(t, svc, altProfile, first).Record.Profile

	_, err := svc.Update(t.Context(), testProject, key, other.ID, other.Revision, second)
	wantErr(t, "Update", err, models.ErrStale)
	wantErr(t, "Delete", svc.Delete(t.Context(), testProject, key, other.ID, other.Revision),
		models.ErrStale)

	if got := store.profiles[other.ID]; got != other {
		t.Errorf("the other profile is %+v, want %+v", got, other)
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
	wantErr(t, "Update(stale)", err, models.ErrStale)
	wantErr(t, "Delete(stale)", svc.Delete(ctx, testProject, key, origID, 1), models.ErrStale)

	store.writeErr = models.ErrStale

	_, err = svc.Update(ctx, testProject, key, origID, 2, first)
	wantErr(t, "Update(write)", err, models.ErrStale)
	wantErr(t, "Delete(write)", svc.Delete(ctx, testProject, key, origID, 2), models.ErrStale)

	store.writeErr = nil

	wantErr(t, "Delete(orig)", svc.Delete(ctx, testProject, key, origID, 2), nil)
	recreated := mustCreate(t, svc, primaryProfile, first)
	newID := recreated.Record.Profile.ID

	_, err = svc.Update(ctx, testProject, key, origID, 1, second)
	wantErr(t, "Update(recreated)", err, models.ErrStale)
	wantErr(t, "Delete(recreated)", svc.Delete(ctx, testProject, key, origID, 1),
		models.ErrStale)

	got := store.profiles[newID]
	if got.ID != newID || got.SecretID != first || got.Revision != 1 {
		t.Fatalf("recreated profile changed: %+v", got)
	}

	wantErr(t, "Delete(new)", svc.Delete(ctx, testProject, key, newID, 1), nil)
	wantErr(t, "Delete(missing)", svc.Delete(ctx, testProject, key, origID, 1),
		models.ErrNotFound)
}
