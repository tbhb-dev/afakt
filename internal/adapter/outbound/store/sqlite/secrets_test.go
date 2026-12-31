// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite_test

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const project = "project_01kc000000e008000000000001" // The migrations add it.

// held is a lock that the test always has.
type held struct{}

func (*held) Held(context.Context) error { return nil }

// openFolder opens the database in folder, and closes it when the test ends.
func openFolder(t *testing.T, folder string) sqlite.Store {
	t.Helper()

	store, err := sqlite.Open(t.Context(), filepath.Join(folder, "server.db"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Close() })

	return store
}

// create makes a secret named name in a service that has the folder's lock.
func create(t *testing.T, service *secrets.Service, name string) secret.Secret {
	t.Helper()

	var record secret.Secret

	record.ProjectID, record.Name = project, name
	record.Type, record.Expiry = secret.ClaudeCodeOAuthToken, secret.ExpiryUnknown

	record, err := service.Create(
		t.Context(),
		"uid:1000",
		record,
		secret.TextData("token", "made-up-value-41d2"),
	)
	if err != nil {
		t.Fatal(err)
	}

	return record
}

// Two servers of one person have a database each, and one keychain. A second start leaves
// the first server's value alone.
func TestServersShareStore(t *testing.T) {
	t.Parallel()

	values, folders := secretstoretest.NewFake(0), []string{t.TempDir(), t.TempDir()}
	start := func(folder string) (*secrets.Service, string) {
		t.Helper()

		var logs bytes.Buffer

		service, err := secrets.Start(
			t.Context(), slog.New(slog.NewTextHandler(&logs, nil)), openFolder(t, folder),
			&held{}, true, values,
		)
		if err != nil {
			t.Fatal(err)
		}

		return service, logs.String()
	}

	first, _ := start(folders[0])
	record := create(t, first, "first")
	before, _ := values.List(t.Context(), "")

	_, logged := start(folders[1])
	after, _ := values.List(t.Context(), "")

	if logged != "" || len(before) != 1 || !slices.Equal(before, after) {
		t.Errorf("the second server logged %q, and made %v of %v", logged, after, before)
	}

	first, _ = start(folders[0])

	grant, err := first.GrantForProfile(t.Context(), record.ID)
	if err != nil {
		t.Fatal(err)
	}

	if string(grant.Value()) != "made-up-value-41d2" {
		t.Errorf("the first server read %q", grant.Value())
	}
}

// The encrypted store of secret values keeps its contract on SQLite.
func TestSecretValues(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "server.db")

	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Close() })

	storetest.SecretValues(t, store, storetest.OpenSQL(t, "sqlite", path))
}

func TestKeySecrets(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	storetest.KeySecrets(t, func() storetest.KeyStore { return openFolder(t, folder) })
}

func TestKeyTypeMigration(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "afakt.db")
	database := storetest.OpenSQL(t, "sqlite", path)

	storetest.KeyTypeMigration(t, sqlite.Migrations(), database, func() error {
		store, err := sqlite.Open(t.Context(), path)
		if err != nil {
			return err
		}

		return store.Close()
	})
}
