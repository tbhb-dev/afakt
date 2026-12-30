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
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"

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
	// The IDs that the property draws for repositories, the odds of two adds of
	// two repositories, and the time in which each add ends.
	firstID, lastID, otherOdds = 10, 19, 3
	addDeadline                = 10 * time.Second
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

func checkRepositoryHistory(test reporter, database *sql.DB) {
	test.Helper()

	checkHistory(test, database, "forge_connections", integration.ConnectionKind)
	checkHistory(test, database, "forge_installations", integration.InstallationKind)
	checkHistory(test, database, "integrations", integration.IntegrationKind)
	checkHistory(test, database, "repositories", integration.RepositoryKind)
}

// RepositoryProperties adds repositories to two projects with two stores, also
// two at once, and compares each answer and the rows with a model. The database
// has no other contract's rows.
func RepositoryProperties(t *testing.T, store, writer RepositoryStore, database *sql.DB) {
	t.Helper()

	model := repositoryModel{
		stores:   []RepositoryStore{store, writer},
		projects: nil,
		rows:     rowSet{},
		database: database,
		runs:     0,
	}

	for _, name := range []string{"one", "two"} {
		record, err := store.InsertProject(t.Context(), name, operator())
		must(t, err)

		model.projects = append(model.projects, record.ID)
	}

	rapid.Check(t, func(run *rapid.T) {
		model.runs++
		run.Repeat(actions{"add": model.add, "add at once": model.addAtOnce})
		checkRepositoryHistory(run, database)
	})
}

// rowSet has a key for each row of the four tables, which starts with the kind.
// A connection has its kind of forge, and a repository its project.
type rowSet map[string]string

type addition struct {
	project, forge string // The forge's address in its one spelling.
	add            integration.NewRepository
}

// apply says whether an add alone would give this answer, and adds its rows.
func (r rowSet) apply(made addition, answer error) bool {
	connection := "connection " + made.forge
	repository := "repository " + made.forge + " " + made.add.ExternalID
	installation := made.forge + " " + made.add.Installation.ExternalID

	if kind, found := r[connection]; found && kind != made.add.Installation.Forge.Kind {
		return errors.Is(answer, integration.ErrInvalid)
	}

	if owner, taken := r[repository]; taken {
		refusal, ok := errors.AsType[integration.TakenError](answer)

		return ok && refusal.SameProject == (owner == made.project)
	}

	r[connection], r[repository] = made.add.Installation.Forge.Kind, made.project
	r["installation "+installation], r["integration "+made.project+" "+installation] = "", ""

	return answer == nil
}

func (r rowSet) counts() string {
	found := map[string]int{}

	for key := range r {
		kind, _, _ := strings.Cut(key, " ")
		found[kind]++
	}

	return fmt.Sprintf("%d %d %d %d ", found["connection"], found["installation"],
		found["integration"], found["repository"])
}

// repositoryModel has each row that's stored. Rows stay, so each run of the
// property has forges of its own.
type repositoryModel struct {
	stores   []RepositoryStore
	projects []string
	rows     rowSet
	database *sql.DB
	runs     int
}

// repository draws a forge and the ID of a repository there.
func (m *repositoryModel) repository(run *rapid.T) (string, string) {
	forge := rapid.SampledFrom([]string{"a", "b"}).Draw(run, "forge")

	return fmt.Sprintf("r%d-%s.test", m.runs, forge),
		strconv.Itoa(rapid.IntRange(firstID, lastID).Draw(run, "repository"))
}

// draw draws an add of the repository, with a spelling of its forge's address.
func (m *repositoryModel) draw(run *rapid.T, forge, external string) addition {
	spelling := rapid.SampledFrom([]string{"https://%s", "HTTPS://%s:443/", "https://%s/"}).
		Draw(run, "spelling")
	drawn := addition{
		project: *pick(run, "project", m.projects),
		forge:   "https://" + forge,
		add: newRepository(fmt.Sprintf(spelling, forge),
			rapid.SampledFrom([]string{"1", "2"}).Draw(run, "installation"), external),
	}
	drawn.add.Installation.Forge.Kind = rapid.SampledFrom(
		[]string{forgeKind, forgeKind, forgeKind, "other"},
	).Draw(run, "kind")

	return drawn
}

func (m *repositoryModel) add(run *rapid.T) {
	forge, external := m.repository(run)
	m.insert(
		run,
		[]RepositoryStore{*pick(run, "store", m.stores)},
		[]addition{m.draw(run, forge, external)},
	)
}

// Two adds at once are mostly of one repository, which is where two projects
// could both get it.
func (m *repositoryModel) addAtOnce(run *rapid.T) {
	forge, external := m.repository(run)
	one := m.draw(run, forge, external)

	if rapid.IntRange(0, otherOdds).Draw(run, "another") == 0 {
		forge, external = m.repository(run)
	}

	m.insert(run, m.stores, []addition{one, m.draw(run, forge, external)})
}

// insert has each store make its add at the same time. All of them end within
// ten seconds, and their answers are those of the adds in some order.
func (m *repositoryModel) insert(run *rapid.T, stores []RepositoryStore, additions []addition) {
	ctx, cancel := context.WithTimeout(run.Context(), addDeadline)
	defer cancel()

	var (
		group   sync.WaitGroup
		answers = make([]error, len(additions))
	)

	for index, made := range additions {
		group.Go(func() {
			_, answers[index] = stores[index].AddRepository(ctx, made.project, made.add, time.Now())
		})
	}

	group.Wait()

	orders := [][]int{{0}}
	if len(additions) > 1 {
		orders = [][]int{{0, 1}, {1, 0}}
	}

	for _, order := range orders {
		rows, explained := maps.Clone(m.rows), true

		for _, index := range order {
			explained = explained && rows.apply(additions[index], answers[index])
		}

		if explained {
			m.rows = rows
			m.check(run, additions)

			return
		}
	}

	run.Logf("adds %+v answered %v", additions, answers)
	run.Fatalf("no order of the adds explains their answers")
}

// check counts the rows of the four tables, and finds the repositories that the
// last adds named.
func (m *repositoryModel) check(run *rapid.T, additions []addition) {
	got := rowCounts(run, m.database)
	expectSame(run, "rows", strings.HasPrefix(got, m.rows.counts()), got, m.rows.counts())

	for _, made := range additions {
		owner, found := m.rows["repository "+made.forge+" "+made.add.ExternalID]

		record, err := (*pick(run, "reader", m.stores)).FindRepository(
			run.Context(), made.add.Installation.Forge.Address, made.add.ExternalID,
		)
		if !found {
			expect(run, "find", err, integration.ErrNotFound)

			continue
		}

		expect(run, "find", err, nil)
		expectSame(run, "find", record.ProjectID == owner, record.ProjectID, owner)
	}
}
