// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Secrets checks records, names and competing writers.
func Secrets(t *testing.T, store, writer port.SecretStore, database *sql.DB) {
	t.Helper()

	ctx, project := t.Context(), defaultProject

	var record secret.Secret

	record.ID, record.ProjectID, record.Name = secret.NewID(time.Now()), project, "claude"
	record.Type, record.Version, record.Revision = secret.ClaudeCodeOAuthToken, 1, 1
	record.State, record.Expiry = secret.Unchecked, secret.ExpiryUnknown
	must(t, store.InsertSecret(ctx, record))
	record = checkSecret(t, store, record)

	duplicate := record
	duplicate.ID = secret.NewID(time.Now())
	wantError(t, writer.InsertSecret(ctx, duplicate), secret.ErrNameTaken)

	// Two writers start from version one and revision one, and one of each loses.
	value := record.Value
	value.Version, value.State = 3, secret.Ready // A reserved version 2 left a gap.
	value.ExpiresAt, value.Expiry = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), secret.ExpiryExact
	must(t, store.MoveSecretVersion(ctx, record.ID, 1, value))
	wantError(t, writer.MoveSecretVersion(ctx, record.ID, 1, value), secret.ErrStale)
	wantError(t, writer.SetSecretState(ctx, record, secret.Missing, ""), secret.ErrStale)

	record.Value, record.Revision = value, 2
	record = checkSecret(t, store, record)

	if record.RotatedAt.IsZero() {
		t.Fatal("a new version without the time of its rotation")
	}

	secretDeletion(t, store, writer, record)
	checkSecretTypes(t, database)
}

// secretDeletion deletes the record and gives its name to a new one.
func secretDeletion(t *testing.T, store, writer port.SecretStore, record secret.Secret) {
	t.Helper()

	ctx, duplicate := t.Context(), record
	duplicate.ID, duplicate.Revision = secret.NewID(time.Now()), 1

	must(t, store.SetSecretState(ctx, record, secret.Deleted, "cleanup-pending"))

	record.State, record.StateReason, record.Revision = secret.Deleted, "cleanup-pending", 3
	checkSecret(t, store, record)

	value := record.Value
	value.Version, value.State = value.Version+1, secret.Ready
	current := record.Version
	wantError(t, store.MoveSecretVersion(ctx, record.ID, current, value), secret.ErrStale)
	wantError(t, store.SetSecretState(ctx, record, secret.Ready, ""), secret.ErrTransition)

	must(t, writer.InsertSecret(ctx, duplicate))
}

// checkSecretTypes expects the schema to allow every type in the table.
func checkSecretTypes(t *testing.T, database *sql.DB) {
	t.Helper()

	for _, kind := range secret.Types() {
		// #nosec G202 -- The table of types is the only input.
		execute(t, database, "UPDATE secrets SET type='"+string(kind)+"' WHERE state<>'deleted'")
	}
}

func checkSecret(t *testing.T, store port.SecretStore, want secret.Secret) secret.Secret {
	t.Helper()

	got, err := store.ReadSecret(t.Context(), want.ID)
	must(t, err)

	if got.CreatedAt.IsZero() {
		t.Fatal("secret without a creation time")
	}

	want.CreatedAt, want.RotatedAt = got.CreatedAt, got.RotatedAt
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("secret: got %+v, want %+v", got, want)
	}

	return got
}

func wantError(t *testing.T, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}
