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

func create() audit.Action { return audit.Action{Name: "secrets.create", Kind: audit.Act} }

func testSecretID(suffix byte) string {
	var random [10]byte

	random[9] = suffix

	return typeid.New("secret", time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), random)
}

func openAuditModule(t *testing.T, path string) (*afaktserver.Module, func() error) {
	t.Helper()

	opened, err := sqlite.Open(t.Context(), path, afaktserver.Migrations())
	if err != nil || opened == nil {
		t.Fatal(err)

		return new(afaktserver.Module), func() error { return nil }
	}

	mod, err := afaktserver.New(opened.For("audit"))
	if err != nil || mod == nil {
		_ = opened.Close()

		t.Fatal(err)

		return new(afaktserver.Module), func() error { return nil }
	}

	return mod, opened.Close
}

func TestNewValidation(t *testing.T) {
	t.Parallel()

	_, err := afaktserver.New(nil)
	if err == nil {
		t.Error("New with nil db succeeded")
	}
}

func TestActionClaimedByTwoModules(t *testing.T) {
	t.Parallel()

	mod, closeDB := openAuditModule(t, sqlitetest.Path(t))

	t.Cleanup(func() { _ = closeDB() })

	_, err := mod.Logger(create())
	if err != nil {
		t.Fatal(err)
	}

	logger, err := mod.Logger(create())
	if err == nil || logger != nil {
		t.Errorf("a second claim = %v, %v; want a refusal", logger, err)
	}
}

func TestHasAcrossRestart(t *testing.T) {
	t.Parallel()

	path := sqlitetest.Path(t)
	secretID := testSecretID(1)

	mod1, close1 := openAuditModule(t, path)

	logger, err := mod1.Logger(create())
	if err != nil || logger == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	var record audit.Record

	record.Action, record.SecretID = create(), secretID
	record.Version, record.Actor = 1, "uid:1000"

	err = logger.Log(t.Context(), record)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}

	err = close1()
	if err != nil {
		t.Fatal(err)
	}

	mod2, close2 := openAuditModule(t, path)

	t.Cleanup(func() { _ = close2() })

	found, err := mod2.Has(t.Context(), create(), secretID)
	if err != nil || !found {
		t.Fatalf("Has after restart = %v, %v; want true, nil", found, err)
	}

	found, err = mod2.Has(t.Context(), create(), testSecretID(2))
	if err != nil || found {
		t.Fatalf("Has of another secret = %v, %v; want false, nil", found, err)
	}
}
