// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"log/slog"
	"testing"

	auditserver "go.tbhb.dev/afakt/internal/modules/audit/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/actions"
	"go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

func openSecretsWithAudit(
	t *testing.T, srv server, secretActions auditserver.SecretActions,
) (*afaktserver.Module, *auditserver.Module, func() error) {
	t.Helper()

	opened, err := sqlite.Open(
		t.Context(),
		srv.database,
		auditserver.Migrations(),
		afaktserver.Migrations(),
	)
	if err != nil || opened == nil {
		t.Fatal(err)

		return new(afaktserver.Module), new(auditserver.Module), func() error { return nil }
	}

	auditMod, err := auditserver.New(opened.For("audit"), secretActions)
	if err != nil || auditMod == nil {
		_ = opened.Close()

		t.Fatal(err)

		return new(afaktserver.Module), new(auditserver.Module), func() error { return nil }
	}

	mod, err := afaktserver.New(afaktserver.Deps{
		DB:           opened.For("secrets"),
		DeploymentID: opened.DeploymentID,
		Audit:        auditMod,
		Hold:         ownership.Hold{Lock: srv.lock, Path: "", Sole: true},
		KeyFile:      srv.keyFile,
		Folder:       srv.folder,
		Home:         "",
		Log:          slog.New(slog.NewTextHandler(srv.log, nil)),
	})
	if err != nil || mod == nil {
		_ = opened.Close()

		t.Fatal(err)

		return new(afaktserver.Module), new(auditserver.Module), func() error { return nil }
	}

	return mod, auditMod, opened.Close
}

func TestCreateLeavesAuditRecordAcrossRestart(t *testing.T) {
	t.Parallel()

	srv := newServer(t)
	secretActions := auditserver.SecretActions{
		Created: actions.Created(),
		Granted: actions.Granted(),
	}

	mod1, _, close1 := openSecretsWithAudit(t, srv, secretActions)

	err := mod1.Start(t.Context())
	if err != nil {
		_ = close1()

		t.Fatal(err)
	}

	created, err := create(t, mod1, secrets.GitHubToken, "work", pasted)
	if err != nil {
		_ = close1()

		t.Fatalf("create: %v", err)
	}

	err = close1()
	if err != nil {
		t.Fatal(err)
	}

	_, auditMod2, close2 := openSecretsWithAudit(t, srv, secretActions)

	t.Cleanup(func() { _ = close2() })

	found, err := auditMod2.HasSecretCreation(t.Context(), created.ID)
	if err != nil || !found {
		t.Fatalf(
			"HasSecretCreation(%q) after restart = %v, %v; want true, nil",
			created.ID,
			found,
			err,
		)
	}
}
