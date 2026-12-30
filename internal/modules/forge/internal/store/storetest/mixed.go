// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/forge"
	"go.tbhb.dev/afakt/internal/platform/history"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// key is the form of an ID that the database keeps.
func (s server) key(test reporter, kind history.Kind, identifier string) string {
	test.Helper()

	found, err := s.handle.ID(kind.IDPrefix(), identifier)
	must(test, err)

	return found
}

// fresh is the key of a new record.
func (s server) fresh(test reporter, kind history.Kind) string {
	test.Helper()

	return s.key(test, kind, typeid.New(kind.IDPrefix(), time.Now(), idbytes.New()))
}

// repositoryRow inserts a repository with columns of records that may not belong
// together.
func (s server) repositoryRow(
	test reporter, projectID, integrationID, connectionID, address string,
) string {
	test.Helper()

	return fmt.Sprintf(`INSERT INTO repositories
		(id, project_id, integration_id, forge_connection_id, forge_address, external_id, name, address)
		VALUES ('%s', '%s', '%s', '%s', '%s', '99', 'repo', 'https://forge.test/a')`,
		s.fresh(test, forge.RepositoryKind), s.key(test, history.Project, projectID),
		s.key(test, forge.IntegrationKind, integrationID),
		s.key(test, forge.ConnectionKind, connectionID), address)
}

// checkMixedRows writes rows that take their project from one record and their
// connection from another, and a default branch over its limit.
func checkMixedRows(t *testing.T, env world) {
	t.Helper()

	const otherAddress = "https://other.test"

	first, second := env.projects.add(), env.projects.add()
	env.first.installed(t, forgeAddress, "1", forge.InstallationActive)
	_, installation := env.first.installed(t, otherAddress, "1", forge.InstallationActive)
	added, err := env.add(t, first, newRepository(forgeAddress, "1", "10"))
	must(t, err)

	row := func(projectID, connectionID, address string) string {
		return env.first.repositoryRow(t, projectID, added.IntegrationID, connectionID, address)
	}
	own := added.Connection.ID
	mixedIntegration := fmt.Sprintf(`INSERT INTO integrations
		(id, project_id, forge_connection_id, forge_installation_id) VALUES ('%s', '%s', '%s', '%s')`,
		env.first.fresh(t, forge.IntegrationKind), env.first.key(t, history.Project, second),
		env.first.key(t, forge.ConnectionKind, own),
		env.first.key(t, forge.InstallationKind, installation.ID))

	refused := "FOREIGN KEY constraint failed"
	if env.postgres {
		refused = "_fkey"
	}

	for _, statement := range []string{
		row(second, own, forgeAddress),
		row(first, installation.ConnectionID, otherAddress),
		// A second address would let a second project take the same ID.
		row(first, own, otherAddress),
		mixedIntegration,
	} {
		wantText(t, env.first.execute(t, statement), refused)
	}

	// The same statement with the columns of one project is fine.
	must(t, env.first.execute(t, row(first, own, forgeAddress)))

	const write, longest = "UPDATE repositories SET default_branch='%s'", 255

	must(t, env.first.execute(t, fmt.Sprintf(write, strings.Repeat("a", longest))))
	wantText(t, env.first.execute(t, fmt.Sprintf(write, strings.Repeat("a", longest+1))),
		"repositories_default_branch_check")

	found, err := env.first.repositories.Find(t.Context(), forgeAddress, "10")
	if err != nil || found.DefaultBranch != strings.Repeat("a", longest) {
		t.Errorf("found %+v, %v", found, err)
	}
}
