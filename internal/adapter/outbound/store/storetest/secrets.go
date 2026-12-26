// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// Secrets checks records, names and competing writers.
func Secrets(t *testing.T, store, writer port.SecretStore, database *sql.DB) {
	t.Helper()

	ctx := t.Context()

	var record secret.Secret

	record.ID, record.ProjectID, record.Name = secret.NewID(
		time.Now(),
		idbytes.New(),
	), defaultProject, "claude"
	record.Type, record.Version, record.Revision = secret.ClaudeCodeOAuthToken, 1, 1
	record.State, record.Expiry = secret.Unchecked, secret.ExpiryUnknown
	duplicate, value := record, record.Value
	duplicate.ID = secret.NewID(time.Now(), idbytes.New())
	value.Version, value.State = 3, secret.Ready // A reserved version 2 left a gap.
	value.ExpiresAt, value.Expiry = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), secret.ExpiryExact

	must(t, store.InsertSecret(ctx, record))
	record = checkSecret(t, store, record)
	wantError(t, writer.InsertSecret(ctx, duplicate), secret.ErrNameTaken)

	// Two writers start from version one and revision one, and one of each loses.
	must(t, store.MoveSecretVersion(ctx, record.ID, 1, value))
	wantError(t, writer.MoveSecretVersion(ctx, record.ID, 1, value), secret.ErrStale)
	wantError(t, writer.SetSecretState(ctx, record, secret.Missing, ""), secret.ErrStale)

	record.Value, record.Revision = value, 2
	record = checkSecret(t, store, record)

	// Deletion is final and frees the name.
	must(t, store.SetSecretState(ctx, record, secret.Deleted, "cleanup-pending"))

	record.State, record.StateReason, record.Revision = secret.Deleted, "cleanup-pending", 3
	checkSecret(t, store, record)

	value.Version++
	wantError(t, store.MoveSecretVersion(ctx, record.ID, record.Version, value), secret.ErrStale)
	wantError(t, store.SetSecretState(ctx, record, secret.Ready, ""), secret.ErrTransition)
	must(t, writer.InsertSecret(ctx, duplicate))

	// The list is sorted by name and leaves out the deleted record.
	earlier := duplicate
	earlier.ID, earlier.Name = secret.NewID(time.Now(), idbytes.New()), "aaa"
	must(t, store.InsertSecret(ctx, earlier))

	listed, err := store.ListSecrets(ctx)
	must(t, err)

	if len(listed) != 2 || listed[0].ID != earlier.ID || listed[1].ID != duplicate.ID {
		t.Fatalf("list: got %+v", listed)
	}

	// The schema allows every secret type.
	for _, kind := range secret.Types() {
		// #nosec G202 -- The list of types is the only input.
		execute(t, database, "UPDATE secrets SET type='"+string(kind)+"' WHERE state<>'deleted'")
	}

	_, err = database.ExecContext(ctx, "UPDATE secrets SET type='github-app-key'")
	if err == nil || !strings.Contains(err.Error(), "secrets_type_check") {
		t.Fatal("the store must reject the old GitHub secret type")
	}
}

func checkSecret(t *testing.T, store port.SecretStore, want secret.Secret) secret.Secret {
	t.Helper()

	got, err := store.ReadSecret(t.Context(), want.ID)
	must(t, err)

	if !sameSecret(got, want) {
		t.Fatalf("secret: got %+v, want %+v", got, want)
	}

	return got
}

// sameSecret compares all but the times of writes, which only have to be there.
func sameSecret(got, want secret.Secret) bool {
	want.CreatedAt, want.RotatedAt = got.CreatedAt, got.RotatedAt
	rotated := !got.RotatedAt.IsZero() // Only a first version has no rotation.

	return !got.CreatedAt.IsZero() && rotated == (got.Version > 1) && reflect.DeepEqual(got, want)
}

func wantError(t *testing.T, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}
