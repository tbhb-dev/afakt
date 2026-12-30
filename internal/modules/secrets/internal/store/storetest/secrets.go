// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package storetest has the contract of the module's store, which runs on SQLite and on
// PostgreSQL.
package storetest

import (
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
)

const defaultProject = "project_01kc000000e008000000000001"

// Secrets checks records, names and competing writers.
func Secrets(t *testing.T, store, writer app.Records, database *sql.DB) {
	t.Helper()

	ctx := t.Context()

	var record secrets.Secret

	record.ID, record.ProjectID, record.Name = secrets.NewID(
		time.Now(),
		idbytes.New(),
	), defaultProject, "claude"
	record.Type, record.Version, record.Revision = secrets.ClaudeCodeOAuthToken, 1, 1
	record.State, record.Expiry = secrets.Unchecked, secrets.ExpiryUnknown
	duplicate, value := record, record.Value
	duplicate.ID = secrets.NewID(time.Now(), idbytes.New())
	value.Version, value.State = 3, secrets.Ready // A reserved version 2 left a gap.
	value.ExpiresAt, value.Expiry = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC), secrets.ExpiryExact

	must(t, store.InsertSecret(ctx, record))
	record = checkSecret(t, store, record)
	wantError(t, writer.InsertSecret(ctx, duplicate), secrets.ErrNameTaken)

	// Two writers start from version one and revision one, and one of each loses.
	must(t, store.MoveSecretVersion(ctx, record.ID, 1, value))
	wantError(t, writer.MoveSecretVersion(ctx, record.ID, 1, value), secrets.ErrStale)
	wantError(t, writer.SetSecretState(ctx, record, secrets.Missing, ""), secrets.ErrStale)

	record.Value, record.Revision = value, 2
	record = checkSecret(t, store, record)

	// Deletion is final and frees the name.
	must(t, store.SetSecretState(ctx, record, secrets.Deleted, "cleanup-pending"))

	record.State, record.StateReason, record.Revision = secrets.Deleted, "cleanup-pending", 3
	checkSecret(t, store, record)

	value.Version++
	wantError(t, store.MoveSecretVersion(ctx, record.ID, record.Version, value), secrets.ErrStale)
	wantError(t, store.SetSecretState(ctx, record, secrets.Ready, ""), secrets.ErrTransition)
	must(t, writer.InsertSecret(ctx, duplicate))

	// The list is sorted by name and leaves out the deleted record.
	earlier := duplicate
	earlier.ID, earlier.Name = secrets.NewID(time.Now(), idbytes.New()), "aaa"
	must(t, store.InsertSecret(ctx, earlier))

	listed, err := store.ListSecrets(ctx)
	must(t, err)

	if len(listed) != 2 || listed[0].ID != earlier.ID || listed[1].ID != duplicate.ID {
		t.Fatalf("list: got %+v", listed)
	}

	// The schema allows every secret type.
	for _, kind := range secrets.Types() {
		execute(t, database, "UPDATE secrets SET type='"+string(kind)+"' WHERE state<>'deleted'")
	}

	_, err = database.ExecContext(ctx, "UPDATE secrets SET type='password'")
	if err == nil || !strings.Contains(err.Error(), "secrets_type_check") {
		t.Fatal("the store must reject a type that nothing has")
	}
}

func checkSecret(t *testing.T, store app.Records, want secrets.Secret) secrets.Secret {
	t.Helper()

	got, err := store.ReadSecret(t.Context(), want.ID)
	must(t, err)

	if !sameSecret(got, want) {
		t.Fatalf("secret: got %+v, want %+v", got, want)
	}

	return got
}

// sameSecret compares all but the times of writes, which only have to be there.
func sameSecret(got, want secrets.Secret) bool {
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

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func execute(t *testing.T, database *sql.DB, statement string) {
	t.Helper()

	_, err := database.ExecContext(t.Context(), statement)
	must(t, err)
}
