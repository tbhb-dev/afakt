// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/integration"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// RepositoryStore is what the contracts of repositories call.
type RepositoryStore interface {
	ProjectStore
	FindRepository(
		ctx context.Context,
		forgeAddress, externalID string,
	) (integration.Repository, error)
}

// Repositories checks that a repository is found under each spelling of its
// forge's address, and that another ID or forge isn't. It writes the rows with
// SQL.
func Repositories(t *testing.T, store RepositoryStore, database *sql.DB, postgres bool) {
	t.Helper()

	ctx := t.Context()
	owner, err := store.InsertProject(ctx, "one", operator())
	must(t, err)

	key := databaseKey(t, postgres)
	stored := func(prefix string) string {
		return key(prefix, typeid.New(prefix, time.Now(), idbytes.New()))
	}
	project := key("project", owner.ID)
	connection, installation := stored("forge_connection"), stored("forge_installation")
	integrated, repository := stored("integration"), stored("repository")

	execute(t, database, fmt.Sprintf(`
		INSERT INTO forge_connections (id, kind, address)
		VALUES ('%[1]s', 'github', 'https://forge.test');
		INSERT INTO forge_installations (id, forge_connection_id, external_id, account_name)
		VALUES ('%[2]s', '%[1]s', '1', 'owner');
		INSERT INTO integrations (id, project_id, forge_connection_id, forge_installation_id)
		VALUES ('%[3]s', '%[5]s', '%[1]s', '%[2]s');
		INSERT INTO repositories (id, project_id, integration_id, forge_connection_id,
			forge_address, external_id, name, address)
		VALUES ('%[4]s', '%[5]s', '%[3]s', '%[1]s', 'https://forge.test', '10', 'repo',
			'https://forge.test/owner/repo');`,
		connection, installation, integrated, repository, project))

	found, err := store.FindRepository(ctx, "HTTPS://Forge.Test:443/", "10")
	must(t, err)

	if found.ProjectID != owner.ID || found.Name != "repo" ||
		found.Installation.Account != "owner" ||
		found.Installation.Forge.Address != "https://forge.test" {
		t.Fatalf("found %+v", found)
	}

	_, err = store.FindRepository(ctx, "https://forge.test", "11")
	wantError(t, err, integration.ErrNotFound)
	_, err = store.FindRepository(ctx, "http://forge.test", "10")
	wantError(t, err, integration.ErrInvalid)
}
