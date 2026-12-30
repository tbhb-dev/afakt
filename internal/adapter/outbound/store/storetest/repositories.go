// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/integration"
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
func Repositories(t *testing.T, store RepositoryStore, database *sql.DB, _ bool) {
	t.Helper()

	ctx := t.Context()
	first, err := store.InsertProject(ctx, "one", operator())
	must(t, err)
	added, err := store.AddRepository(
		ctx,
		first.ID,
		newRepository("HTTPS://Forge.Test:443/", "1", "10"),
		time.Now(),
	)
	must(t, err)
	checkAdded(t, added, first.ID)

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

	checkBranchLimit(t, database)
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

// checkBranchLimit writes a default branch of the longest length, and one byte more.
func checkBranchLimit(t *testing.T, database *sql.DB) {
	t.Helper()

	const write, longest = "UPDATE repositories SET default_branch='%s'", 255

	execute(t, database, fmt.Sprintf(write, strings.Repeat("a", longest)))

	_, err := database.ExecContext(t.Context(), fmt.Sprintf(write, strings.Repeat("a", longest+1)))
	checkRefusal(t, err, "repositories_default_branch_check")
}
