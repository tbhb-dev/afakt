// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"io/fs"
	"log/slog"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// KeyStore is what a server's secrets and LLM profiles need of its database.
type KeyStore interface {
	secrets.Database
	llmprofiles.Store
	Close() error
}

type heldLock struct{}

func (heldLock) Held(context.Context) error { return nil }

// KeySecrets creates a secret of each type of key, and expects both after a restart, when no
// LLM provider's profile and no pull can have one. open opens the same database each time.
func KeySecrets(t *testing.T, open func() KeyStore) {
	t.Helper()

	ctx, values := t.Context(), secretstoretest.NewFake(0)
	store := open()
	service := startService(t, store, values)
	made := []struct {
		kind   secret.Type
		fields map[string]any
	}{
		{secret.GitHubApp, map[string]any{"appID": float64(1<<53 - 1), "privateKey": "made-up-1"}},
		{secret.SSHKey, map[string]any{"privateKey": "made-up-2"}},
	}
	created := make([]secret.Secret, 0, len(made))

	for _, one := range made {
		var record secret.Secret

		record.ProjectID, record.Name, record.Type = defaultProject, string(one.kind), one.kind
		record.Expiry = secret.ExpiryUnknown

		record, err := service.Create(ctx, "uid:1000", record, secret.NewData(one.fields))
		must(t, err)

		created = append(created, record)
	}

	must(t, store.Close())

	store = open()
	service = startService(t, store, values)
	profiles := llmprofiles.New(store, store, service)

	deployment, err := store.DeploymentID(ctx)
	must(t, err)

	for _, record := range created {
		got, err := service.View(ctx, record.ID)
		must(t, err)

		if got.Type != record.Type || got.State != record.State || got.Version != 1 {
			t.Errorf("after the restart: %+v, want %+v", got, record)
		}

		_, err = values.Get(ctx, secret.Key(deployment, record.ID, 1))
		must(t, err)

		for _, provider := range llmprofile.Providers() {
			_, err = profiles.Create(ctx, defaultProject, string(provider), "keys", record.ID)
			wantError(t, err, llmprofile.ErrSecretTypeMismatch)
		}

		_, err = service.GrantForProfile(ctx, record.ID)
		wantError(t, err, secrets.ErrNotAllowed)
		_, err = service.GrantModelRequests(ctx, record.ID, "launch")
		wantError(t, err, secrets.ErrNotAllowed)
	}

	_, err = service.GrantImagePull(ctx, defaultProject)
	wantError(t, err, workload.ErrNoImageToken)
	must(t, store.Close())
}

func startService(t *testing.T, store KeyStore, values secrets.ValueStore) *secrets.Service {
	t.Helper()

	service, err := secrets.Start(t.Context(), slog.New(slog.DiscardHandler), store, heldLock{},
		true, values)
	if err != nil || service == nil {
		t.Fatal(err)

		return new(secrets.Service) // For nilaway, which doesn't see that Fatal ends the test.
	}

	return service
}

// KeyTypeMigration expects the rows from before the types of keys to stay, and the database
// to take those types afterward. open migrates the database the rest of the way.
func KeyTypeMigration(
	t *testing.T, migrations fs.FS, database *sql.DB, open func() error,
) {
	t.Helper()

	const before, row = 37, "00000000-0000-7000-8000-000000000001"

	MigrateTo(t, migrations, before, database)
	execute(t, database, `
		INSERT INTO secrets (id, project_id, name, type, state, version, expiry)
		SELECT '`+row+`', id, 'claude', 'claude-code-oauth-token', 'ready', 1, 'unknown'
		FROM projects;
		INSERT INTO llm_profiles (id, project_id, provider, name, secret_id)
		SELECT '`+row+`', id, 'claude-code', 'primary', '`+row+`' FROM projects`)
	must(t, open())

	var name, kind string

	must(t, database.QueryRowContext(t.Context(), `SELECT secrets.name, secrets.type
		FROM secrets JOIN llm_profiles ON secrets.id = llm_profiles.secret_id`).Scan(&name, &kind))

	if name != "claude" || kind != string(secret.ClaudeCodeOAuthToken) {
		t.Errorf("the profile's secret: %q of type %q", name, kind)
	}

	for _, kind := range []secret.Type{secret.SSHKey, secret.GitHubApp} {
		execute(t, database, "UPDATE secrets SET type='"+string(kind)+"'")
	}
}
