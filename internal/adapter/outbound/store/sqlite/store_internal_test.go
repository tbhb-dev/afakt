// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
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

func TestSecretTypeMigration(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "store.db")
	database := storetest.OpenSQL(t, "sqlite", address(file))

	for index, name := range records.Files(migrations) {
		if index == 14 {
			break
		}

		data, err := migrations.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		_, err = database.ExecContext(ctx, string(data))
		if err != nil {
			t.Fatal(err)
		}
	}

	const seed = `
		CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL);
		INSERT INTO schema_migrations VALUES (14, false);
		INSERT INTO secrets (id, project_id, name, type, state, version, expiry)
		SELECT 'token', id, 'claude', 'claude-code-oauth-token', 'ready', 1, 'unknown' FROM projects;
		INSERT INTO llm_profiles (id, project_id, provider, name, secret_id)
		SELECT 'profile', id, 'claude-code', 'primary', 'token' FROM projects`

	_, err := database.ExecContext(ctx, seed)
	if err != nil {
		t.Fatal(err)
	}

	store, err := Open(ctx, file)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = store.Close() })

	var kind string

	err = database.QueryRowContext(ctx, `SELECT type FROM secrets JOIN llm_profiles
		ON secrets.id = llm_profiles.secret_id WHERE llm_profiles.id = 'profile'`).Scan(&kind)
	if err != nil || kind != "claude-code-oauth-token" {
		t.Fatalf("the profile's secret: got %q, %v", kind, err)
	}

	_, err = database.ExecContext(ctx, "DELETE FROM secrets WHERE id = 'token'")
	if !strings.Contains(fmt.Sprint(err), "FOREIGN KEY constraint failed") {
		t.Fatalf("the foreign key must prevent deletion: %v", err)
	}
}
