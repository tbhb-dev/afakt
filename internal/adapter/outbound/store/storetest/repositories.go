// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/integration"
	"go.tbhb.dev/afakt/internal/domain/project"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// RepositoryStore is what the contracts of repositories call.
type RepositoryStore interface {
	ProjectStore
	AddRepository(
		ctx context.Context, projectID string, n integration.NewRepository, now time.Time,
	) (integration.Repository, error)
	FindRepository(
		ctx context.Context,
		forgeAddress, externalID string,
	) (integration.Repository, error)
}

const (
	forgeAddress = "https://forge.test"
	forgeKind    = "github"
	accountName  = "owner"
	repoName     = "repo"
)

func newRepository(forge, installation, external string) integration.NewRepository {
	var repository integration.NewRepository

	repository.Installation.Forge = integration.Forge{Kind: forgeKind, Address: forge}
	repository.Installation.ExternalID, repository.Installation.Account = installation, accountName
	repository.ExternalID, repository.Name = external, repoName
	repository.Address = strings.TrimSuffix(forge, "/") + "/owner/repo"

	return repository
}

// Repositories checks that a repository is found under each spelling of its
// forge's address, that a refused add leaves nothing, that each new record has
// its history and event, and that the database refuses a row that mixes two
// projects or two forges. The database has no other contract's rows.
func Repositories(t *testing.T, store RepositoryStore, database *sql.DB, postgres bool) {
	t.Helper()

	ctx := t.Context()
	first, err := store.InsertProject(ctx, "one", operator())
	must(t, err)
	second, err := store.InsertProject(ctx, "two", operator())
	must(t, err)

	added, err := store.AddRepository(
		ctx,
		first.ID,
		newRepository("HTTPS://Forge.Test:443/", "1", "10"),
		time.Now(),
	)
	must(t, err)
	checkAdded(t, added, first.ID)
	checkFirstRevisions(t, database, added, postgres)

	for _, spelling := range []string{forgeAddress, "https://FORGE.TEST:443/"} {
		found, err := store.FindRepository(ctx, spelling, "10")
		if err != nil || found != added {
			t.Fatalf("found %+v, %v, want %+v", found, err, added)
		}
	}

	_, err = store.FindRepository(ctx, forgeAddress, "11")
	wantError(t, err, integration.ErrNotFound)
	_, err = store.FindRepository(ctx, "http://forge.test", "10")
	wantError(t, err, integration.ErrInvalid)

	// A second repository of the same installation has the same integration, and
	// the installation keeps its account name.
	renamed := newRepository(forgeAddress, "1", "11")
	renamed.Installation.Account = "renamed"
	next, err := store.AddRepository(ctx, first.ID, renamed, time.Now())
	must(t, err)

	if next.IntegrationID != added.IntegrationID || next.Installation != added.Installation {
		t.Fatalf("second repository %+v, want the integration of %+v", next, added)
	}

	checkRefusedAdds(t, store, database, first.ID, second.ID)
	checkRefusedEvents(t, store, database, second.ID, postgres)
	checkMixedRows(t, store, database, added, second.ID, postgres)
	checkBranchLimit(t, database)
	checkRepositoryHistory(t, database)
}

func checkAdded(t *testing.T, added integration.Repository, projectID string) {
	t.Helper()

	installation := added.Installation
	if added.ProjectID != projectID || added.Revision != 1 || added.DefaultBranch != "" ||
		installation.Forge != (integration.Forge{Kind: forgeKind, Address: forgeAddress}) ||
		added.Address != forgeAddress+"/owner/repo" || installation.Account != accountName ||
		added.ExternalID != "10" || added.Name != repoName || !added.CreatedAt.Equal(added.UpdatedAt) {
		t.Fatalf("added %+v", added)
	}
}

// firstRevision is what the history has of one record of the first add.
type firstRevision struct {
	kind    history.Kind
	project string
	fields  map[string]string
}

func firstRevisions(added integration.Repository) []firstRevision {
	installation := added.Installation

	return []firstRevision{
		{
			integration.ConnectionKind,
			"",
			map[string]string{"kind": forgeKind, "address": forgeAddress},
		},
		{
			integration.InstallationKind,
			"",
			map[string]string{
				"forgeConnectionID": installation.ConnectionID,
				"externalID":        "1",
				"accountName":       accountName,
			},
		},
		{
			integration.IntegrationKind,
			added.ProjectID,
			map[string]string{
				"forgeConnectionID":   installation.ConnectionID,
				"forgeInstallationID": installation.ID,
			},
		},
		{
			integration.RepositoryKind,
			added.ProjectID,
			map[string]string{
				"integrationID": added.IntegrationID,
				"externalID":    "10",
				"name":          repoName,
				"address":       added.Address,
			},
		},
	}
}

// checkFirstRevisions reads the history of the four records of the first add.
func checkFirstRevisions(
	t *testing.T,
	database *sql.DB,
	added integration.Repository,
	postgres bool,
) {
	t.Helper()

	key := databaseKey(t, postgres)

	for _, revision := range firstRevisions(added) {
		var (
			owner         sql.NullString
			actor, stored string
			fields        map[string]string
		)

		const query = "SELECT project_id, actor_kind, changed_fields FROM record_revisions WHERE record_kind=$1"

		row := database.QueryRowContext(t.Context(), query, string(revision.kind))
		must(t, row.Scan(&owner, &actor, &stored))
		must(t, json.Unmarshal([]byte(stored), &fields))

		project := ""
		if revision.project != "" {
			project = key("project", revision.project)
		}

		if owner.String != project || actor != string(history.Operator) ||
			!maps.Equal(fields, revision.fields) {
			t.Errorf(
				"project %q, actor %s, fields %v, want %+v",
				owner.String,
				actor,
				fields,
				revision,
			)
		}
	}
}

// rowCounts has the rows of the four tables of repositories, and of the history
// and the outbox.
func rowCounts(test reporter, database *sql.DB) string {
	test.Helper()

	var found string

	const query = `SELECT (SELECT count(*) FROM forge_connections) || ' ' ||
		(SELECT count(*) FROM forge_installations) || ' ' || (SELECT count(*) FROM integrations) || ' ' ||
		(SELECT count(*) FROM repositories) || ' ' || (SELECT count(*) FROM record_revisions) || ' ' ||
		(SELECT count(*) FROM outbox_messages)`

	err := database.QueryRowContext(test.Context(), query).Scan(&found)
	if err != nil {
		test.Fatalf("count rows: %v", err)
	}

	return found
}

// checkRefusedAdds has repository 10 in the first project already.
func checkRefusedAdds(t *testing.T, store RepositoryStore, database *sql.DB, first, second string) {
	t.Helper()

	otherKind := newRepository(forgeAddress, "2", "12")
	otherKind.Installation.Forge.Kind = "other"
	invalid := newRepository(forgeAddress, "2", "012")
	free := newRepository("https://free.test", "1", "12")
	before := rowCounts(t, database)

	for _, attempt := range []struct {
		project string
		add     integration.NewRepository
		want    error
	}{
		// The installation and the integration would be new.
		{second, newRepository("https://Forge.test", "2", "10"), integration.TakenError{SameProject: false}},
		{first, newRepository(forgeAddress, "2", "10"), integration.TakenError{SameProject: true}},
		{first, otherKind, integration.ErrInvalid},
		{first, invalid, integration.ErrInvalid},
		{"project_missing", free, project.ErrNotFound},
		{typeid.New("project", time.Now(), idbytes.New()), free, project.ErrNotFound},
	} {
		_, err := store.AddRepository(t.Context(), attempt.project, attempt.add, time.Now())
		wantError(t, err, attempt.want)

		if taken, ok := errors.AsType[integration.TakenError](err); ok {
			wantError(t, taken, integration.ErrRepositoryTaken)
		}
	}

	if after := rowCounts(t, database); after != before {
		t.Fatalf("rows %s after refused adds, want %s", after, before)
	}
}

// checkRefusedEvents makes the event of each of the four records fail in turn,
// and expects nothing of the add to stay. The repository's is the last write.
func checkRefusedEvents(
	t *testing.T, store RepositoryStore, database *sql.DB, projectID string, postgres bool,
) {
	t.Helper()

	before := rowCounts(t, database)
	kinds := []history.Kind{
		integration.ConnectionKind, integration.InstallationKind,
		integration.IntegrationKind, integration.RepositoryKind,
	}

	for _, kind := range kinds {
		allow := refuseEvents(t, database, postgres, "%."+string(kind)+".%")
		_, err := store.AddRepository(
			t.Context(),
			projectID,
			newRepository("https://new.test", "1", "10"),
			time.Now(),
		)
		checkRefusal(t, err, "no outbox today")
		allow()

		if after := rowCounts(t, database); after != before {
			t.Fatalf("rows %s after a refused event of %s, want %s", after, kind, before)
		}
	}
}

// checkMixedRows writes rows that take their project from one record and their
// connection from another.
func checkMixedRows(
	t *testing.T, store RepositoryStore, database *sql.DB,
	added integration.Repository, secondProject string, postgres bool,
) {
	t.Helper()

	other, err := store.AddRepository(
		t.Context(),
		secondProject,
		newRepository("https://other.test", "1", "10"),
		time.Now(),
	)
	must(t, err)

	key := databaseKey(t, postgres)
	stored := func(kind history.Kind, value string) string { return key(kind.IDPrefix(), value) }
	fresh := func(kind history.Kind) string {
		return stored(kind, integration.NewID(kind, time.Now(), idbytes.New()))
	}
	repository := func(projectID, integrationID, connectionID, forge string) string {
		return fmt.Sprintf(`INSERT INTO repositories
			(id, project_id, integration_id, forge_connection_id, forge_address, external_id, name, address)
			VALUES ('%s', '%s', '%s', '%s', '%s', '99', 'repo', 'https://forge.test/a')`,
			fresh(integration.RepositoryKind), stored(history.Project, projectID),
			stored(integration.IntegrationKind, integrationID),
			stored(integration.ConnectionKind, connectionID), forge)
	}
	connection, installation := added.Installation.ConnectionID, other.Installation.ID
	mixedIntegration := fmt.Sprintf(
		`INSERT INTO integrations
		(id, project_id, forge_connection_id, forge_installation_id) VALUES ('%s', '%s', '%s', '%s')`,
		fresh(integration.IntegrationKind),
		stored(history.Project, added.ProjectID),
		stored(
			integration.ConnectionKind,
			connection,
		),
		stored(integration.InstallationKind, installation),
	)

	for _, statement := range []string{
		repository(secondProject, added.IntegrationID, connection, forgeAddress),
		repository(added.ProjectID, added.IntegrationID, other.Installation.ConnectionID, "https://other.test"),
		// A second address would let a second project take the same ID.
		repository(added.ProjectID, added.IntegrationID, connection, "https://other.test"),
		mixedIntegration,
	} {
		refused := "FOREIGN KEY constraint failed"
		if postgres {
			refused = "_fkey"
		}

		_, err = database.ExecContext(t.Context(), statement)
		checkRefusal(t, err, refused)
	}

	// The same statement with the columns of one project is fine.
	execute(t, database, repository(added.ProjectID, added.IntegrationID, connection, forgeAddress))
	execute(t, database, "DELETE FROM repositories WHERE external_id='99'")
}

// checkBranchLimit writes a default branch of the longest length, and one byte more.
func checkBranchLimit(t *testing.T, database *sql.DB) {
	t.Helper()

	const write, longest = "UPDATE repositories SET default_branch='%s'", 255

	execute(t, database, fmt.Sprintf(write, strings.Repeat("a", longest)))

	_, err := database.ExecContext(t.Context(), fmt.Sprintf(write, strings.Repeat("a", longest+1)))
	checkRefusal(t, err, "repositories_default_branch_check")
}

func checkRepositoryHistory(test reporter, database *sql.DB) {
	test.Helper()

	checkHistory(test, database, "forge_connections", integration.ConnectionKind)
	checkHistory(test, database, "forge_installations", integration.InstallationKind)
	checkHistory(test, database, "integrations", integration.IntegrationKind)
	checkHistory(test, database, "repositories", integration.RepositoryKind)
}
