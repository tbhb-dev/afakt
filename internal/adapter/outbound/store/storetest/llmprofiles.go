// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

type profileStore interface {
	llmprofiles.Store
	secrets.Records
}

// LLMProfiles checks profiles, their secrets and competing writers.
func LLMProfiles(t *testing.T, store profileStore, writer llmprofiles.Store) {
	t.Helper()

	ctx, now := t.Context(), time.Now()
	first := profileSecret(t, store, "profile-first")
	second := profileSecret(t, store, "profile-second")

	var older llmprofile.Profile

	older.ID, older.ProjectID, older.SecretID = llmprofile.NewID(
		now,
		idbytes.New(),
	), defaultProject, first.ID
	older.Ref, older.Revision = llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: "primary"}, 1

	newer := older
	newer.ID, newer.Ref.Name = llmprofile.NewID(now.Add(time.Second), idbytes.New()), otherName
	newer.SecretID = second.ID

	duplicate := older
	duplicate.ID = llmprofile.NewID(now, idbytes.New())

	must(t, store.InsertLLMProfile(ctx, older))
	wantError(t, writer.InsertLLMProfile(ctx, duplicate), llmprofile.ErrExists)
	must(t, store.InsertLLMProfile(ctx, newer))

	older = checkProfile(t, store, older, first)
	newer = checkProfile(t, store, newer, second)

	checkProfileList(t, store, "", newer.ID, older.ID)
	checkProfileList(t, store, first.ID, older.ID)
	checkNoProfile(t, store, older)

	// Two writers start from revision one, and the second one loses.
	must(t, store.UpdateLLMProfileSecret(ctx, older.ID, 1, second.ID))
	wantError(t, writer.UpdateLLMProfileSecret(ctx, older.ID, 1, first.ID), llmprofile.ErrStale)
	wantError(t, writer.DeleteLLMProfile(ctx, older.ID, 1), llmprofile.ErrStale)

	older.SecretID, older.Revision = second.ID, older.Revision+1
	older = checkProfile(t, store, older, second)

	// Deleting frees the name.
	must(t, store.DeleteLLMProfile(ctx, older.ID, older.Revision))
	wantError(t, writer.DeleteLLMProfile(ctx, older.ID, older.Revision), llmprofile.ErrStale)
	must(t, store.InsertLLMProfile(ctx, duplicate))

	// A profile outlives its secret's deletion.
	must(t, store.SetSecretState(ctx, first, secret.Deleted, ""))

	first.State = secret.Deleted
	checkProfile(t, store, duplicate, first)
	checkProfileProviders(t, store, duplicate, first)
	checkProfileIDs(t, store, duplicate)
	checkUnavailable(t, store, duplicate)
}

// checkUnavailable ends the reads of a model request before they get an answer.
func checkUnavailable(t *testing.T, store profileStore, known llmprofile.Profile) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var key llmprofile.Lookup

	key.Ref = known.Ref
	_, err := store.ReadLLMProfile(ctx, known.ProjectID, key)
	wantError(t, err, secret.ErrDatabaseUnavailable)

	_, err = store.ReadSecret(ctx, known.SecretID)
	wantError(t, err, secret.ErrDatabaseUnavailable)
}

func profileSecret(t *testing.T, store secrets.Records, name string) secret.Secret {
	t.Helper()

	var record secret.Secret

	record.ID, record.ProjectID, record.Name = secret.NewID(
		time.Now(),
		idbytes.New(),
	), defaultProject, name
	record.Type, record.Version, record.Revision = secret.ClaudeCodeOAuthToken, 3, 1
	record.State, record.Expiry = secret.Unchecked, secret.ExpiryUnknown

	must(t, store.InsertSecret(t.Context(), record))

	return record
}

// checkProfile reads by Ref and by ID, and returns what both found.
func checkProfile(
	t *testing.T, store llmprofiles.Store, want llmprofile.Profile, held secret.Secret,
) llmprofile.Profile {
	t.Helper()

	var byRef, byID llmprofile.Lookup

	byRef.Ref, byID.ID = want.Ref, want.ID

	var got llmprofile.Record

	for _, key := range []llmprofile.Lookup{byRef, byID} {
		record, err := store.ReadLLMProfile(t.Context(), want.ProjectID, key)
		must(t, err)

		want.CreatedAt, want.UpdatedAt = record.Profile.CreatedAt, record.Profile.UpdatedAt
		if want.CreatedAt.IsZero() || want.UpdatedAt.Before(want.CreatedAt) ||
			!reflect.DeepEqual(record.Profile, want) || record.SecretName != held.Name ||
			record.SecretState != held.State || record.SecretVersion != held.Version {
			t.Fatalf("profile: got %+v, want %+v of %+v", record, want, held)
		}

		got = record
	}

	return got.Profile
}

// checkNoProfile expects nothing for an unknown Ref or ID, or in another project.
func checkNoProfile(t *testing.T, store llmprofiles.Store, known llmprofile.Profile) {
	t.Helper()

	var unknownRef, unknownID, ref, identifier llmprofile.Lookup

	unknownRef.Ref, unknownID.ID = known.Ref, llmprofile.NewID(time.Now(), idbytes.New())
	unknownRef.Ref.Name, ref.Ref, identifier.ID = "unknown", known.Ref, known.ID

	for _, key := range []llmprofile.Lookup{unknownRef, unknownID} {
		_, err := store.ReadLLMProfile(t.Context(), known.ProjectID, key)
		wantError(t, err, llmprofile.ErrNotFound)
	}

	other := typeid.New("project", time.Now(), idbytes.New())

	for _, key := range []llmprofile.Lookup{ref, identifier} {
		_, err := store.ReadLLMProfile(t.Context(), other, key)
		wantError(t, err, llmprofile.ErrNotFound)
	}

	listed, err := store.ListLLMProfiles(t.Context(), other, "")
	must(t, err)

	if len(listed) != 0 {
		t.Fatalf("list of another project: %+v", listed)
	}
}

func checkProfileList(t *testing.T, store llmprofiles.Store, secretID string, want ...string) {
	t.Helper()

	records, err := store.ListLLMProfiles(t.Context(), defaultProject, secretID)
	must(t, err)

	var got []string //nolint:prealloc // Nil without records.

	for _, record := range records {
		got = append(got, record.Profile.ID)
	}

	if !slices.Equal(got, want) {
		t.Fatalf("list: got %v, want %v", got, want)
	}
}

// checkProfileProviders expects the schema to allow exactly the domain's providers,
// and a read by Ref to return the profile of the provider that it names.
func checkProfileProviders(
	t *testing.T, store llmprofiles.Store, profile llmprofile.Profile, held secret.Secret,
) {
	t.Helper()

	profile.Ref.Name = "every"

	providers := llmprofile.Providers()
	profiles := make([]llmprofile.Profile, 0, len(providers))

	for _, provider := range providers {
		profile.ID, profile.Ref.Provider = llmprofile.NewID(time.Now(), idbytes.New()), provider
		must(t, store.InsertLLMProfile(t.Context(), profile))

		profiles = append(profiles, profile)
	}

	for _, want := range profiles {
		checkProfile(t, store, want, held)
	}

	profile.ID, profile.Ref.Provider = llmprofile.NewID(time.Now(), idbytes.New()), otherName
	checkRefusal(t, store.InsertLLMProfile(t.Context(), profile), "llm_profiles_provider_check")
}

// checkProfileIDs expects each method to refuse text that isn't an ID.
func checkProfileIDs(t *testing.T, store llmprofiles.Store, known llmprofile.Profile) {
	t.Helper()

	const text = "bad"

	ctx, bad := t.Context(), known

	bad.ID = text
	wantError(t, store.InsertLLMProfile(ctx, bad), typeid.ErrID)
	wantError(t, store.UpdateLLMProfileSecret(ctx, text, 1, known.SecretID), typeid.ErrID)
	wantError(t, store.DeleteLLMProfile(ctx, text, 1), typeid.ErrID)

	var key llmprofile.Lookup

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

// LockedProfile checks that a profile that can't be read for another writer's lock counts
// as an unavailable database, which a model request tells its harness.
func LockedProfile(t *testing.T, store records.Store) {
	t.Helper()

	var key llmprofile.Lookup

	key.Ref.Provider, key.Ref.Name = llmprofile.ClaudeCode, "try"

	_, err := store.ReadLLMProfile(t.Context(), "project_01kc000000e008000000000001", key)
	wantError(t, err, secret.ErrDatabaseUnavailable)
}
