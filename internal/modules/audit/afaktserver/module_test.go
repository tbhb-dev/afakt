// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/audit/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	createActionName = "secrets.create"
	grantActionName  = "secrets.grant"
)

func testActions() afaktserver.SecretActions {
	return afaktserver.SecretActions{
		Created: audit.Action{Name: createActionName, Kind: audit.Act},
		Granted: audit.Action{Name: grantActionName, Kind: audit.HandOver},
	}
}

func testSecretID(suffix byte) string {
	var random [10]byte

	random[9] = suffix

	return typeid.New("secret", time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), random)
}

func openAuditModule(
	t *testing.T, path string, actions afaktserver.SecretActions,
) (*afaktserver.Module, func() error) {
	t.Helper()

	opened, err := sqlite.Open(t.Context(), path, afaktserver.Migrations())
	if err != nil || opened == nil {
		t.Fatal(err)

		return new(afaktserver.Module), func() error { return nil }
	}

	mod, err := afaktserver.New(opened.For("audit"), actions)
	if err != nil || mod == nil {
		_ = opened.Close()

		t.Fatal(err)

		return new(afaktserver.Module), func() error { return nil }
	}

	return mod, opened.Close
}

func TestNewValidation(t *testing.T) {
	t.Parallel()

	_, err := afaktserver.New(nil, testActions())
	if err == nil {
		t.Error("New with nil db succeeded")
	}

	path := sqlitetest.Path(t)

	opened, err := sqlite.Open(t.Context(), path, afaktserver.Migrations())
	if err != nil || opened == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = opened.Close() })

	var empty afaktserver.SecretActions

	_, err = afaktserver.New(opened.For("audit"), empty)
	if err == nil {
		t.Error("New with empty actions succeeded")
	}

	dup := afaktserver.SecretActions{
		Created: audit.Action{Name: createActionName, Kind: audit.Act},
		Granted: audit.Action{Name: createActionName, Kind: audit.HandOver},
	}

	_, err = afaktserver.New(opened.For("audit"), dup)
	if err == nil {
		t.Error("New with duplicate action names succeeded")
	}
}

func TestAppendAndHasAcrossRestart(t *testing.T) {
	t.Parallel()

	path := sqlitetest.Path(t)
	actions := testActions()
	secretID := testSecretID(1)

	mod1, close1 := openAuditModule(t, path, actions)

	var entry audit.Entry

	entry.Action = actions.Created
	entry.SecretID = secretID
	entry.Version = 1
	entry.Actor = "uid:1000"

	err := mod1.AppendSecretAudit(t.Context(), entry)
	if err != nil {
		t.Fatalf("AppendSecretAudit: %v", err)
	}

	var unclaimed audit.Entry

	unclaimed.Action = audit.Action{Name: "secrets.other", Kind: audit.Act}
	unclaimed.SecretID = secretID
	unclaimed.Version = 1

	err = mod1.AppendSecretAudit(t.Context(), unclaimed)
	if err == nil {
		t.Error("AppendSecretAudit accepted unclaimed action")
	}

	err = close1()
	if err != nil {
		t.Fatal(err)
	}

	mod2, close2 := openAuditModule(t, path, actions)

	t.Cleanup(func() { _ = close2() })

	found, err := mod2.HasSecretCreation(t.Context(), secretID)
	if err != nil || !found {
		t.Fatalf("HasSecretCreation after restart = %v, %v; want true, nil", found, err)
	}

	found, err = mod2.HasSecretCreation(t.Context(), testSecretID(2))
	if err != nil || found {
		t.Fatalf("HasSecretCreation missing = %v, %v; want false, nil", found, err)
	}
}
