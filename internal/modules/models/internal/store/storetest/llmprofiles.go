// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package storetest has the contract of the module's store, which runs on SQLite and on
// PostgreSQL.
package storetest

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	defaultProject = "project_01kc000000e008000000000001"
	otherName      = "other"
)

// LLMProfiles checks profiles and competing writers. store and writer are on one empty
// database.
func LLMProfiles(t *testing.T, store, writer app.Store) {
	t.Helper()

	ctx, now := t.Context(), time.Now()
	first, second := secrets.NewID(now, idbytes.New()), secrets.NewID(now, idbytes.New())

	var older models.Profile

	older.ID, older.ProjectID, older.SecretID = models.NewID(now, idbytes.New()),
		defaultProject, first
	older.Ref, older.Revision = models.Ref{Provider: models.ClaudeCode, Name: "primary"}, 1

	newer := older
	newer.ID, newer.Ref.Name = models.NewID(now.Add(time.Second), idbytes.New()), otherName
	newer.SecretID = second

	duplicate := older
	duplicate.ID = models.NewID(now, idbytes.New())

	must(t, store.InsertLLMProfile(ctx, older))
	wantError(t, writer.InsertLLMProfile(ctx, duplicate), models.ErrExists)
	must(t, store.InsertLLMProfile(ctx, newer))

	older = checkProfile(t, store, older)
	newer = checkProfile(t, store, newer)

	checkProfileList(t, store, "", newer.ID, older.ID)
	checkProfileList(t, store, first, older.ID)
	checkNoProfile(t, store, older)

	// Two writers start from revision one, and the second one loses.
	must(t, store.UpdateLLMProfileSecret(ctx, older.ID, 1, second))
	wantError(t, writer.UpdateLLMProfileSecret(ctx, older.ID, 1, first), models.ErrStale)
	wantError(t, writer.DeleteLLMProfile(ctx, older.ID, 1), models.ErrStale)

	older.SecretID, older.Revision = second, older.Revision+1
	older = checkProfile(t, store, older)

	// Deleting frees the name.
	must(t, store.DeleteLLMProfile(ctx, older.ID, older.Revision))
	wantError(t, writer.DeleteLLMProfile(ctx, older.ID, older.Revision), models.ErrStale)
	must(t, store.InsertLLMProfile(ctx, duplicate))

	checkProfileProviders(t, store, duplicate)
	checkProfileIDs(t, store, duplicate)
	checkUnavailable(t, store, duplicate)
}

// LockedProfile checks that a profile that can't be read for another writer's lock counts
// as an unavailable database, which a model request tells its harness.
func LockedProfile(t *testing.T, store app.Store) {
	t.Helper()

	var key models.Lookup

	key.Ref.Provider, key.Ref.Name = models.ClaudeCode, "try"

	_, err := store.ReadLLMProfile(t.Context(), defaultProject, key)
	wantError(t, err, secrets.ErrDatabaseUnavailable)
}

// checkUnavailable ends the read of a model request before it gets an answer.
func checkUnavailable(t *testing.T, store app.Store, known models.Profile) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var key models.Lookup

	key.Ref = known.Ref
	_, err := store.ReadLLMProfile(ctx, known.ProjectID, key)
	wantError(t, err, secrets.ErrDatabaseUnavailable)
}

// checkProfile reads by Ref and by ID, and returns what both found.
func checkProfile(t *testing.T, store app.Store, want models.Profile) models.Profile {
	t.Helper()

	var byRef, byID models.Lookup

	byRef.Ref, byID.ID = want.Ref, want.ID

	var got models.Profile

	for _, key := range []models.Lookup{byRef, byID} {
		profile, err := store.ReadLLMProfile(t.Context(), want.ProjectID, key)
		must(t, err)

		want.CreatedAt, want.UpdatedAt = profile.CreatedAt, profile.UpdatedAt
		if want.CreatedAt.IsZero() || want.UpdatedAt.Before(want.CreatedAt) ||
			!reflect.DeepEqual(profile, want) {
			t.Fatalf("profile: got %+v, want %+v", profile, want)
		}

		got = profile
	}

	return got
}

// checkNoProfile expects nothing for an unknown Ref or ID, or in another project.
func checkNoProfile(t *testing.T, store app.Store, known models.Profile) {
	t.Helper()

	var unknownRef, unknownID, ref, identifier models.Lookup

	unknownRef.Ref, unknownID.ID = known.Ref, models.NewID(time.Now(), idbytes.New())
	unknownRef.Ref.Name, ref.Ref, identifier.ID = "unknown", known.Ref, known.ID

	for _, key := range []models.Lookup{unknownRef, unknownID} {
		_, err := store.ReadLLMProfile(t.Context(), known.ProjectID, key)
		wantError(t, err, models.ErrNotFound)
	}

	other := typeid.New("project", time.Now(), idbytes.New())

	for _, key := range []models.Lookup{ref, identifier} {
		_, err := store.ReadLLMProfile(t.Context(), other, key)
		wantError(t, err, models.ErrNotFound)
	}

	listed, err := store.ListLLMProfiles(t.Context(), other, "")
	must(t, err)

	if len(listed) != 0 {
		t.Fatalf("list of another project: %+v", listed)
	}
}

func checkProfileList(t *testing.T, store app.Store, secretID string, want ...string) {
	t.Helper()

	profiles, err := store.ListLLMProfiles(t.Context(), defaultProject, secretID)
	must(t, err)

	got := make([]string, 0, len(profiles))

	for _, profile := range profiles {
		got = append(got, profile.ID)
	}

	if !slices.Equal(got, want) {
		t.Fatalf("list: got %v, want %v", got, want)
	}
}

// checkProfileProviders expects the schema to allow exactly the module's providers,
// and a read by Ref to return the profile of the provider that it names.
func checkProfileProviders(t *testing.T, store app.Store, profile models.Profile) {
	t.Helper()

	profile.Ref.Name = "every"

	providers := models.Providers()
	profiles := make([]models.Profile, 0, len(providers))

	for _, provider := range providers {
		profile.ID, profile.Ref.Provider = models.NewID(time.Now(), idbytes.New()), provider
		must(t, store.InsertLLMProfile(t.Context(), profile))

		profiles = append(profiles, profile)
	}

	for _, want := range profiles {
		checkProfile(t, store, want)
	}

	const constraint = "llm_profiles_provider_check"

	profile.ID, profile.Ref.Provider = models.NewID(time.Now(), idbytes.New()), otherName

	err := store.InsertLLMProfile(t.Context(), profile)
	if err == nil || !strings.Contains(err.Error(), constraint) {
		t.Fatalf("got %v, want an error about %q", err, constraint)
	}
}

// checkProfileIDs expects each method to refuse text that isn't an ID.
func checkProfileIDs(t *testing.T, store app.Store, known models.Profile) {
	t.Helper()

	const text = "bad"

	ctx, bad := t.Context(), known

	bad.ID = text
	wantError(t, store.InsertLLMProfile(ctx, bad), typeid.ErrID)
	wantError(t, store.UpdateLLMProfileSecret(ctx, text, 1, known.SecretID), typeid.ErrID)
	wantError(t, store.DeleteLLMProfile(ctx, text, 1), typeid.ErrID)

	var key models.Lookup

	key.ID = text

	for _, project := range []string{known.ProjectID, text} {
		_, err := store.ReadLLMProfile(ctx, project, key)
		wantError(t, err, typeid.ErrID)
	}

	for _, ids := range [][2]string{{text, ""}, {known.ProjectID, text}} {
		_, err := store.ListLLMProfiles(ctx, ids[0], ids[1])
		wantError(t, err, typeid.ErrID)
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func wantError(t *testing.T, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}
