// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

const project = "project_01kc000000e008000000000001" // The migrations add it.

// held is a lock that the test can lose.
type held struct{ err error }

func (h *held) Held(context.Context) error { return h.err }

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

// A crash between the audit entry and the record leaves a value that only the audit table
// explains. Start deletes it, and with a lost lock it refuses to start.
func TestStartUsesAuditTable(t *testing.T) {
	t.Parallel()

	const value = "made-up-value-7c31"

	store := openFolder(t, t.TempDir())
	values, logs := secretstoretest.NewFake(0), &bytes.Buffer{}
	log, lock := slog.New(slog.NewTextHandler(logs, nil)), &held{nil}
	orphan := secret.NewID(time.Now(), idbytes.New())

	var entry secret.AuditEntry

	entry.Event, entry.SecretID, entry.Version, entry.Actor = secret.Created, orphan, 1, "uid:1000"

	err := store.AppendSecretAudit(t.Context(), entry)
	if err != nil {
		t.Fatal(err)
	}

	deployment, err := store.DeploymentID(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, err = values.Put(t.Context(), secret.Key(deployment, orphan, 1), []byte(value))
	if err == nil {
		_, err = secrets.Start(t.Context(), log, store, lock, true, values)
	}

	if err != nil {
		t.Fatal(err)
	}

	keys, err := values.List(t.Context(), "")
	if err != nil || len(keys) != 0 {
		t.Fatalf("keys = %v, %v, want none", keys, err)
	}

	values.Fail(secret.ErrSecretStoreUnavailable)

	_, err = secrets.Start(t.Context(), log, store, lock, true, values)
	if err != nil {
		t.Fatalf("Start(store away) = %v, want a start", err)
	}

	values.Fail(nil)

	lock.err = ownership.ErrServerLockLost

	_, err = secrets.Start(t.Context(), log, store, lock, true, values)
	if !errors.Is(err, ownership.ErrServerLockLost) {
		t.Fatalf("Start(lost) = %v, want ErrServerLockLost", err)
	}

	if strings.Contains(logs.String(), value) {
		t.Errorf("logs contain secret value: %s", logs.String())
	}
}

// create makes a secret named name in a service that has the folder's lock.
func create(t *testing.T, service *secrets.Service, name string) secret.Secret {
	t.Helper()

	var record secret.Secret

	record.ProjectID, record.Name = project, name
	record.Type, record.Expiry = secret.ClaudeCodeOAuthToken, secret.ExpiryUnknown

	record, err := service.Create(t.Context(), "uid:1000", record, []byte("made-up-value-41d2"))
	if err != nil {
		t.Fatal(err)
	}

	return record
}

// A secret made before a restart is in the database and in the store of values after it.
func TestSecretSurvivesRestart(t *testing.T) {
	t.Parallel()

	folder, values := t.TempDir(), secretstoretest.NewFake(0)
	log := slog.New(slog.DiscardHandler)

	// serve runs use against one start of the server, then stops it.
	serve := func(use func(sqlite.Store, *secrets.Service)) {
		t.Helper()

		lock, _, err := sqlite.Folder{State: folder, Log: log}.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = lock.Release() }()

		store, err := sqlite.Open(t.Context(), filepath.Join(folder, "server.db"))
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = store.Close() }()

		service, err := secrets.Start(t.Context(), log, store, lock, true, values)
		if err != nil {
			t.Fatal(err)
		}

		use(store, service)
	}

	var record secret.Secret

	serve(func(_ sqlite.Store, service *secrets.Service) { record = create(t, service, "made-up") })
	serve(func(store sqlite.Store, _ *secrets.Service) {
		kept, err := store.ReadSecret(t.Context(), record.ID)
		if err != nil || kept.Name != "made-up" {
			t.Errorf("after a restart: %+v, %v", kept, err)
		}
	})

	keys, err := values.List(t.Context(), "")
	if err != nil || len(keys) != 1 {
		t.Errorf("values after a restart: %v, %v", keys, err)
	}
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
			&held{nil}, true, values,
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
