// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"log/slog"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/encrypted"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
)

// Server is one start of a server on its database: the module's store, the database's ID,
// and what ends the server.
type Server struct {
	Store interface {
		app.Records
		encrypted.Rows
	}
	DeploymentID func(context.Context) (string, error)
	Close        func() error
}

type heldLock struct{}

func (heldLock) Held(context.Context) error { return nil }

// auditLog stands in for the module audit, which keeps no entry of secrets yet.
type auditLog struct{ entries []audit.Entry }

func (l *auditLog) AppendSecretAudit(_ context.Context, entry audit.Entry) error {
	l.entries = append(l.entries, entry)

	return nil
}

func (*auditLog) HasSecretCreation(context.Context, string) (bool, error) { return false, nil }

type database struct {
	app.Records
	*auditLog

	deployment func(context.Context) (string, error)
}

func (d database) DeploymentID(ctx context.Context) (string, error) { return d.deployment(ctx) }

// KeySecrets creates a secret of each type that no LLM provider has, with encrypted values
// in the database, and expects all of them after a restart. No grant of the LLM gateway or
// of an image pull can have one. open opens the same database each time.
func KeySecrets(t *testing.T, open func() Server) {
	t.Helper()

	ctx, key, log := t.Context(), madeUpKey(t), &auditLog{entries: nil}
	server := open()
	service := startService(t, server, key, log)
	created := createKeys(t, service)

	must(t, server.Close())

	server = open()
	service = startService(t, server, key, log)

	deployment, err := server.DeploymentID(ctx)
	must(t, err)

	values := encrypted.New(server.Store, key)

	for _, record := range created {
		got, err := service.View(ctx, record.ID)
		must(t, err)

		if got.Type != record.Type || got.State != record.State || got.Version != 1 {
			t.Errorf("after the restart: %+v, want %+v", got, record)
		}

		_, err = values.Get(ctx, domain.Key(deployment, record.ID, 1))
		must(t, err)

		_, err = service.GrantForProfile(ctx, record.ID)
		wantError(t, err, secrets.ErrNotAllowed)
		_, err = service.GrantModelRequests(ctx, record.ID, "launch")
		wantError(t, err, secrets.ErrNotAllowed)
	}

	// The one type that a workload's proxy can have.
	granted, err := service.GrantWorkload(ctx, defaultProject,
		[]string{string(secrets.GitHubToken)})
	must(t, err)

	if token := granted[string(secrets.GitHubToken)].Text("token"); token != "made-up-3" {
		t.Error("a workload got another value than the person saved")
	}

	_, err = service.GrantImagePull(ctx, defaultProject)
	wantError(t, err, secrets.ErrNoImageToken)
	must(t, server.Close())
}

// createKeys saves a secret of each type of key and of a GitHub token.
func createKeys(t *testing.T, service *app.Service) []secrets.Secret {
	t.Helper()

	made := []struct {
		kind   secrets.Type
		fields map[string]any
	}{
		{secrets.GitHubApp, map[string]any{"appID": float64(1<<53 - 1), "privateKey": "made-up-1"}},
		{secrets.SSHKey, map[string]any{"privateKey": "made-up-2"}},
		{secrets.GitHubToken, map[string]any{"token": "made-up-3"}},
	}
	created := make([]secrets.Secret, 0, len(made))

	for _, one := range made {
		var record secrets.Secret

		record.ProjectID, record.Name, record.Type = defaultProject, string(one.kind), one.kind
		record.Expiry = secrets.ExpiryUnknown

		record, err := service.Create(t.Context(), "uid:1000", record, secrets.NewData(one.fields))
		must(t, err)

		created = append(created, record)
	}

	return created
}

func startService(t *testing.T, server Server, key encrypted.Key, log *auditLog) *app.Service {
	t.Helper()

	service, err := app.Start(t.Context(), slog.New(slog.DiscardHandler),
		database{server.Store, log, server.DeploymentID}, heldLock{}, true,
		encrypted.New(server.Store, key))
	if err != nil || service == nil {
		t.Fatal(err)

		return new(app.Service) // For nilaway, which doesn't see that Fatal ends the test.
	}

	return service
}
