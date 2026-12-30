// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"database/sql"
	"io/fs"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/audit/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	createActionName = "secrets.create"
	grantActionName  = "secrets.grant"
	testActor        = "uid:1000"
)

type fixture func(t *testing.T) (store.Store, *sql.DB)

type opener func(context.Context, string, ...fs.FS) (*database.DB, error)

func openStore(t *testing.T, open opener, address string) store.Store {
	t.Helper()

	opened, err := open(t.Context(), address, store.Migrations())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = opened.Close() })

	return store.New(opened.For("audit"))
}

func onSQLite(t *testing.T) (store.Store, *sql.DB) {
	t.Helper()

	path := sqlitetest.Path(t)
	auditStore := openStore(t, sqlite.Open, path)

	return auditStore, databasetest.OpenSQL(t, "sqlite", path+"?_pragma=busy_timeout(5000)")
}

func onPostgreSQL(t *testing.T) (store.Store, *sql.DB) {
	t.Helper()

	address := pgtest.Address(t)
	auditStore := openStore(t, postgres.Open, address)

	return auditStore, databasetest.OpenSQL(t, "pgx", address)
}

func testID(prefix string, suffix byte) string {
	var random [10]byte

	random[9] = suffix

	return typeid.New(prefix, time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC), random)
}

func createRecord(action audit.Action, secretID string) audit.Record {
	var record audit.Record

	record.Action = action
	record.SecretID = secretID
	record.Version = 1
	record.Actor = testActor

	return record
}

func grantRecord(
	action audit.Action, secretID, grantID, part, purpose, launchID string,
) audit.Record {
	var record audit.Record

	record.Action = action
	record.SecretID = secretID
	record.Version = 1
	record.GrantID = grantID
	record.Part = part
	record.Purpose = purpose
	record.LaunchID = launchID

	return record
}

func checkWriteAndHas(t *testing.T, setup fixture) {
	t.Helper()

	createAction := audit.Action{Name: createActionName, Kind: audit.Act}
	grantAction := audit.Action{Name: grantActionName, Kind: audit.HandOver}

	auditStore, _ := setup(t)
	secretID := testID("secret", 1)
	otherID := testID("secret", 2)

	has, err := auditStore.Has(t.Context(), createAction, secretID)
	if err != nil || has {
		t.Fatalf("Has before write = %v, %v; want false, nil", has, err)
	}

	err = auditStore.Write(t.Context(), createRecord(createAction, secretID))
	if err != nil {
		t.Fatalf("Write create: %v", err)
	}

	has, err = auditStore.Has(t.Context(), createAction, secretID)
	if err != nil || !has {
		t.Fatalf("Has after write = %v, %v; want true, nil", has, err)
	}

	has, err = auditStore.Has(t.Context(), grantAction, secretID)
	if err != nil || has {
		t.Fatalf("Has wrong action = %v, %v; want false, nil", has, err)
	}

	has, err = auditStore.Has(t.Context(), createAction, otherID)
	if err != nil || has {
		t.Fatalf("Has other secret = %v, %v; want false, nil", has, err)
	}

	checkGrantWrites(t, auditStore, grantAction, secretID)
}

func checkGrantWrites(
	t *testing.T, auditStore store.Store, grantAction audit.Action, secretID string,
) {
	t.Helper()

	err := auditStore.Write(
		t.Context(),
		grantRecord(grantAction, secretID, testID("grant", 1), "llm-gateway", "profile-load", ""),
	)
	if err != nil {
		t.Fatalf("Write profile-load grant: %v", err)
	}

	err = auditStore.Write(
		t.Context(),
		grantRecord(
			grantAction, secretID, testID("grant", 2),
			"llm-gateway", "model-requests", testID("agent_launch", 1),
		),
	)
	if err != nil {
		t.Fatalf("Write model-requests grant: %v", err)
	}

	err = auditStore.Write(
		t.Context(),
		grantRecord(grantAction, secretID, testID("grant", 3), "image-registry", "image-pull", ""),
	)
	if err != nil {
		t.Fatalf("Write image-pull grant: %v", err)
	}
}

func checkValidation(t *testing.T, setup fixture) {
	t.Helper()

	createAction := audit.Action{Name: createActionName, Kind: audit.Act}
	changeAction := audit.Action{Name: createActionName, Kind: audit.Change}
	afterAction := audit.Action{Name: createActionName, Kind: audit.After}

	auditStore, _ := setup(t)

	err := auditStore.Write(t.Context(), createRecord(changeAction, testID("secret", 3)))
	if err == nil {
		t.Fatal("Write Change without transaction succeeded")
	}

	err = auditStore.Write(t.Context(), createRecord(afterAction, testID("secret", 4)))
	if err != nil {
		t.Fatalf("Write After: %v", err)
	}

	var emptyRecord audit.Record

	err = auditStore.Write(t.Context(), emptyRecord)
	if err == nil {
		t.Error("Write empty action succeeded")
	}

	var emptyAction audit.Action

	_, err = auditStore.Has(t.Context(), emptyAction, testID("secret", 4))
	if err == nil {
		t.Error("Has empty action succeeded")
	}

	bogusAction := audit.Action{Name: createActionName, Kind: "bogus"}

	err = auditStore.Write(t.Context(), createRecord(bogusAction, testID("secret", 4)))
	if err == nil {
		t.Error("Write unknown kind succeeded")
	}

	err = auditStore.Write(t.Context(), createRecord(createAction, "not-a-secret-id"))
	if err == nil {
		t.Error("Write invalid secret ID succeeded")
	}
}

func checkAppendOnly(t *testing.T, setup fixture) {
	t.Helper()

	createAction := audit.Action{Name: createActionName, Kind: audit.Act}
	auditStore, inspect := setup(t)

	err := auditStore.Write(t.Context(), createRecord(createAction, testID("secret", 5)))
	if err != nil {
		t.Fatal(err)
	}

	_, err = inspect.ExecContext(
		t.Context(),
		`UPDATE secret_audit_events SET version = 2`,
	)
	if err == nil {
		t.Error("UPDATE on secret_audit_events succeeded")
	}

	_, err = inspect.ExecContext(
		t.Context(),
		`DELETE FROM secret_audit_events`,
	)
	if err == nil {
		t.Error("DELETE on secret_audit_events succeeded")
	}
}

func checkAuditStore(t *testing.T, setup fixture) {
	t.Helper()

	t.Run("write and has", func(t *testing.T) {
		t.Parallel()
		checkWriteAndHas(t, setup)
	})

	t.Run("validation", func(t *testing.T) {
		t.Parallel()
		checkValidation(t, setup)
	})

	t.Run("append only", func(t *testing.T) {
		t.Parallel()
		checkAppendOnly(t, setup)
	})
}

func TestSQLite(t *testing.T) {
	t.Parallel()

	checkAuditStore(t, onSQLite)
}

func TestPostgreSQL(t *testing.T) {
	t.Parallel()

	checkAuditStore(t, onPostgreSQL)
}
