// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// SQLite's defaults can lose the last commit in a power failure.
func TestDurable(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "store.db")

	for path, want := range map[string][2]int{
		file:                       {3, 1}, // EXTRA, and on.
		file + "?_synchronous=off": {0, 1},
	} {
		database := storetest.OpenSQL(t, "sqlite", address(path))

		var got [2]int

		const query = "SELECT synchronous, fullfsync FROM pragma_synchronous, pragma_fullfsync"

		err := database.QueryRowContext(t.Context(), query).Scan(&got[0], &got[1])
		if err != nil || got != want {
			t.Errorf("%s: synchronous and fullfsync are %v, want %v: %v", path, got, want, err)
		}
	}
}

// migrateFrom opens a store on a database that has only the first migrations, and these rows.
func migrateFrom(t *testing.T, version int, rows string) (Store, *sql.DB) {
	t.Helper()

	file := filepath.Join(t.TempDir(), "store.db")
	database := storetest.OpenSQL(t, "sqlite", address(file))

	var setup strings.Builder

	for index, name := range records.Files(migrations) {
		if index == version {
			break
		}

		data, err := migrations.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}

		setup.Write(data)
	}

	fmt.Fprintf(&setup, `
		CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL);
		INSERT INTO schema_migrations VALUES (%d, false);`, version)
	setup.WriteString(rows)

	_, err := database.ExecContext(t.Context(), setup.String())
	if err != nil {
		t.Fatal(err)
	}

	store, err := Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Close() })

	return store, database
}

func TestSecretTypeMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, database := migrateFrom(t, 14, `
		INSERT INTO secrets (id, project_id, name, type, state, version, expiry)
		SELECT 'token', id, 'claude', 'claude-code-oauth-token', 'ready', 1, 'unknown' FROM projects;
		INSERT INTO llm_profiles (id, project_id, provider, name, secret_id)
		SELECT 'profile', id, 'claude-code', 'primary', 'token' FROM projects`)

	var kind string

	err := database.QueryRowContext(ctx, `SELECT type FROM secrets JOIN llm_profiles
		ON secrets.id = llm_profiles.secret_id WHERE llm_profiles.id = 'profile'`).Scan(&kind)
	if err != nil || kind != "claude-code-oauth-token" {
		t.Fatalf("the profile's secret: got %q, %v", kind, err)
	}

	_, err = database.ExecContext(ctx, "DELETE FROM secrets WHERE id = 'token'")
	if !strings.Contains(fmt.Sprint(err), "FOREIGN KEY constraint failed") {
		t.Fatalf("the foreign key must prevent deletion: %v", err)
	}
}

// The new checks on part and purpose also cover a created entry, which has neither.
func TestAuditMigration(t *testing.T) {
	t.Parallel()

	var created, granted secret.AuditEntry

	created.Event, created.SecretID = secret.Created, secret.NewID(time.Now(), idbytes.New())
	created.Version, created.Actor = 1, "user"
	granted.Event, granted.SecretID, granted.Version = secret.Granted, created.SecretID, 1
	granted.GrantID = secret.NewGrantID(time.Now(), idbytes.New())
	granted.Part, granted.Purpose = secret.LLMGateway, secret.ProfileLoad

	store, _ := migrateFrom(t, 16, fmt.Sprintf(`
		INSERT INTO secret_audit_events (event, secret_id, version, actor)
		VALUES ('created', '%s', 1, 'user');
		INSERT INTO secret_audit_events (event, secret_id, version, grant_id, part, purpose)
		VALUES ('granted', '%s', 1, '%s', 'llm-gateway', 'profile-load')`,
		created.SecretID, created.SecretID, granted.GrantID))

	var everything secret.AuditQuery

	got, err := store.ReadSecretAudit(t.Context(), everything)
	if err != nil || len(got) != 2 || got[0].AuditEntry != created || got[1].AuditEntry != granted {
		t.Fatalf("entries after the migration: %+v, %v", got, err)
	}
}
