// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/project"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// hyphenated is a name that sorts before "a0" by bytes, and not in every collation.
const projectsTable, hyphenated, standardName = "projects", "a-b", "default"

// otherName is a second name, such as of a second project.
const otherName = "other"

// ProjectStore is what the contracts of projects call.
type ProjectStore interface {
	InsertProject(ctx context.Context, name string, actor history.Actor) (project.Project, error)
	ReadProject(ctx context.Context, ref string) (project.Project, error)
	ListProjects(ctx context.Context) ([]project.Project, error)
}

func operator() history.Actor { return history.Actor{Kind: history.Operator, ID: ""} }

// Projects checks names, references, the order of the list, and that a project,
// its history and its event exist together. The database has no other contract's
// rows.
func Projects(t *testing.T, store ProjectStore, database *sql.DB, postgres bool) {
	t.Helper()

	ctx := t.Context()
	checkHistory(t, database, projectsTable, history.Project) // The default one.

	// A name that looks like the default project's ID is a name.
	lookalike := strings.TrimPrefix(defaultProject, "project_")
	// By bytes, a hyphen comes before a digit, and a digit before a letter.
	names := []string{lookalike, hyphenated, "a0", "ab"}
	created := map[string]project.Project{}

	for _, name := range []string{"ab", "a0", lookalike, hyphenated} {
		record, err := store.InsertProject(ctx, name, operator())
		must(t, err)

		created[name] = record
	}

	checkProjectRead(t, store, lookalike, created[lookalike])
	checkProjectRead(t, store, created["ab"].ID, created["ab"])
	checkProjectRead(t, store, "ab", created["ab"])

	standard, err := store.ReadProject(ctx, defaultProject)
	if err != nil || standard.Name != standardName || standard.ID != defaultProject {
		t.Fatalf("read %s: %+v, %v", defaultProject, standard, err)
	}

	for _, ref := range []string{"missing", "project_missing", typeid.New("project", time.Now(), idbytes.New())} {
		_, err = store.ReadProject(ctx, ref)
		wantError(t, err, project.ErrNotFound)
	}

	listed, err := store.ListProjects(ctx)
	must(t, err)

	got := make([]string, 0, len(listed))

	for _, record := range listed {
		got = append(got, record.Name)
	}

	if want := slices.Concat(names, []string{standardName}); !slices.Equal(got, want) {
		t.Fatalf("listed %q, want %q", got, want)
	}

	before := counts(t, database)

	for name, want := range map[string]error{"ab": project.ErrNameTaken, "A": project.ErrInvalidName} {
		_, err = store.InsertProject(ctx, name, operator())
		wantError(t, err, want)
	}

	if after := counts(t, database); after != before {
		t.Fatalf("rows %s after two refused names, want %s", after, before)
	}

	checkHistory(t, database, projectsTable, history.Project)
	checkFields(t, database, created["ab"].ID, `{"name":"ab"}`, postgres)
	checkRefusedEvent(t, store, database, postgres)
	checkAppendOnly(t, database, postgres)
	checkHistory(t, database, projectsTable, history.Project)
}

func checkProjectRead(t *testing.T, store ProjectStore, ref string, want project.Project) {
	t.Helper()

	got, err := store.ReadProject(t.Context(), ref)
	if err != nil || got != want {
		t.Fatalf("read %q: %+v, %v, want %+v", ref, got, err, want)
	}
}

func checkFields(t *testing.T, database *sql.DB, identifier, want string, postgres bool) {
	t.Helper()

	var fields string

	const query = "SELECT changed_fields FROM record_revisions WHERE record_id=$1"

	key := databaseKey(t, postgres)("project", identifier)
	must(t, database.QueryRowContext(t.Context(), query, key).Scan(&fields))

	if got := strings.ReplaceAll(fields, " ", ""); got != want {
		t.Fatalf("changed fields %s, want %s", got, want)
	}
}

// counts has the rows of the three tables that a new project adds to.
func counts(t *testing.T, database *sql.DB) string {
	t.Helper()

	var found string

	const query = `SELECT (SELECT count(*) FROM projects) || ' ' ||
		(SELECT count(*) FROM record_revisions) || ' ' || (SELECT count(*) FROM outbox_messages)`

	must(t, database.QueryRowContext(t.Context(), query).Scan(&found))

	return found
}

// checkRefusedEvent makes the last of the three writes fail.
func checkRefusedEvent(t *testing.T, store ProjectStore, database *sql.DB, postgres bool) {
	t.Helper()

	before := counts(t, database)
	allow := refuseEvents(t, database, postgres, "%")

	_, err := store.InsertProject(t.Context(), "refused", operator())
	checkRefusal(t, err, "no outbox today")
	allow()

	if after := counts(t, database); after != before {
		t.Fatalf("rows %s after a refused event, want %s", after, before)
	}
}

// refuseEvents has the outbox refuse the events whose subject is like this, until
// the function that it returns runs.
func refuseEvents(t *testing.T, database *sql.DB, postgres bool, subjects string) func() {
	t.Helper()

	refuse := `CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
		WHEN NEW.subject LIKE '` + subjects + `'
		BEGIN SELECT RAISE(ABORT, 'no outbox today'); END`
	allow := "DROP TRIGGER refuse_messages"

	if postgres {
		refuse = `CREATE FUNCTION refuse_messages() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN RAISE EXCEPTION 'no outbox today'; END $$;
			CREATE TRIGGER refuse_messages BEFORE INSERT ON outbox_messages
			FOR EACH ROW WHEN (NEW.subject LIKE '` + subjects + `') EXECUTE FUNCTION refuse_messages()`
		allow = "DROP TRIGGER refuse_messages ON outbox_messages; DROP FUNCTION refuse_messages()"
	}

	execute(t, database, refuse)

	return func() { execute(t, database, allow) }
}

// checkAppendOnly tries to change and delete history rows.
func checkAppendOnly(t *testing.T, database *sql.DB, postgres bool) {
	t.Helper()

	const (
		columns = `record_revisions (id, project_id, record_kind, record_id, revision,
			actor_kind, happened_at, reason, changed_fields)`
		same  = `project_id, record_kind, record_id, revision, actor_kind, happened_at, 'other', changed_fields`
		rows  = " FROM record_revisions WHERE revision=1 LIMIT 1"
		newID = "'record_revision_01kc000000e008000000000009', "
	)

	const refused = "record_revisions is append-only"

	attempts := map[string]string{
		"UPDATE record_revisions SET reason='other'":                           refused,
		"DELETE FROM record_revisions":                                         refused,
		"INSERT OR REPLACE INTO " + columns + " SELECT id, " + same + rows:     refused,
		"INSERT OR REPLACE INTO " + columns + " SELECT " + newID + same + rows: refused,
		// The same ID at another revision.
		"INSERT OR REPLACE INTO " + columns + " SELECT id, " +
			strings.Replace(same, "revision,", "revision+1,", 1) + rows: refused,
		// A rowid would be one more key that a new row could replace an old one by.
		"INSERT OR REPLACE INTO record_revisions (rowid, id) VALUES (1, 'x')": "rowid",
	}

	if postgres {
		fresh := strings.Replace(
			newID,
			"record_revision_01kc000000e008000000000009",
			"019b0000-0000-7000-8000-000000000009",
			1,
		)
		attempts = map[string]string{
			"UPDATE record_revisions SET reason='other'": refused,
			"DELETE FROM record_revisions":               refused,
			"TRUNCATE record_revisions":                  refused,
			"INSERT INTO " + columns + " SELECT id, " + same + rows +
				" ON CONFLICT (id) DO UPDATE SET reason='other'": refused,
			"INSERT INTO " + columns + " SELECT id, " + same + rows:     "record_revisions_",
			"INSERT INTO " + columns + " SELECT " + fresh + same + rows: "record_revisions_record_id_revision_key",
		}
	}

	const snapshot = "SELECT count(*) || ' ' || count(reason) FROM record_revisions"

	var before, after string

	must(t, database.QueryRowContext(t.Context(), snapshot).Scan(&before))

	for attempt, want := range attempts {
		_, err := database.ExecContext(t.Context(), attempt)
		checkRefusal(t, err, want)
	}

	must(t, database.QueryRowContext(t.Context(), snapshot).Scan(&after))

	if after != before {
		t.Fatalf("history rows and reasons: %s, want %s", after, before)
	}
}

// ProjectProperties creates and lists projects with two stores in any order, also
// the same name at once.
func ProjectProperties(t *testing.T, store, writer ProjectStore, database *sql.DB) {
	t.Helper()

	kept, err := store.ListProjects(t.Context())
	must(t, err)

	model := projectModel{stores: []ProjectStore{store, writer}, kept: kept, runs: 0}

	rapid.Check(t, func(run *rapid.T) {
		model.runs++
		run.Repeat(
			actions{
				"create":         model.create,
				"create at once": model.createAtOnce,
				"list":           model.list,
			},
		)
		checkHistory(run, database, projectsTable, history.Project)
	})
}

// projectModel has each project that's stored. Projects stay, so each run of the
// property has names of its own.
type projectModel struct {
	stores []ProjectStore
	kept   []project.Project
	runs   int
}

func (m *projectModel) name(run *rapid.T) string {
	suffix := rapid.SampledFrom([]string{"a", hyphenated, "ab", "a0"}).Draw(run, "name")

	return fmt.Sprintf("r%d-%s", m.runs, suffix)
}

func (m *projectModel) create(run *rapid.T) {
	chosen := m.name(run)
	m.insert(run, []ProjectStore{*pick(run, "store", m.stores)}, chosen)
}

func (m *projectModel) createAtOnce(run *rapid.T) { m.insert(run, m.stores, m.name(run)) }

// insert has each writer create the name at the same time. One wins a free name,
// and nobody a taken one.
func (m *projectModel) insert(run *rapid.T, writers []ProjectStore, name string) {
	want := 1
	if slices.ContainsFunc(
		m.kept,
		func(record project.Project) bool { return record.Name == name },
	) {
		want = 0
	}

	var (
		group    sync.WaitGroup
		attempts = make([]project.Project, len(writers))
		failures = make([]error, len(writers))
	)

	for index, writer := range writers {
		group.Go(func() {
			attempts[index], failures[index] = writer.InsertProject(run.Context(), name, operator())
		})
	}

	group.Wait()

	wins := 0

	for index, failure := range failures {
		if failure != nil {
			expect(run, "insert", failure, project.ErrNameTaken)

			continue
		}

		wins++

		m.kept = append(m.kept, attempts[index])
	}

	expectSame(run, "insert", wins == want, wins, want)
}

func (m *projectModel) list(run *rapid.T) {
	got, err := (*pick(run, "store", m.stores)).ListProjects(run.Context())
	expect(run, "list", err, nil)

	slices.SortFunc(
		m.kept,
		func(a, b project.Project) int { return strings.Compare(a.Name, b.Name) },
	)
	expectSame(run, "list", slices.Equal(got, m.kept), got, m.kept)
}

// writerEnv names the database that a child process creates a project in.
const writerEnv, committed = "AFAKT_TEST_PROJECT_WRITER", "committed\n"

// OpenProjects opens a store as the server does in production.
type OpenProjects func(ctx context.Context, database string) (records.Store, error)

// HoldProject is the whole of a test named TestProjectWriter, which
// [ProjectSurvives] runs in a child process. In a normal run it does nothing.
func HoldProject(t *testing.T, open OpenProjects) {
	t.Helper()

	database := os.Getenv(writerEnv)
	if database == "" {
		return
	}

	store, err := open(t.Context(), database)
	must(t, err)
	_, err = store.InsertProject(t.Context(), "survivor", operator())
	must(t, err)

	_, err = os.Stdout.WriteString(committed)
	must(t, err)

	// The parent kills this process. Its own end closes the input.
	_, _ = io.Copy(io.Discard, os.Stdin)
}

// ProjectSurvives ends a process right after the store confirms a new project,
// and expects the project, its history and its waiting event.
func ProjectSurvives(t *testing.T, open OpenProjects, database string, look *sql.DB) {
	t.Helper()

	startChild(t, "TestProjectWriter", writerEnv+"="+database, committed)()

	store, err := open(t.Context(), database)
	must(t, err)

	defer func() { must(t, store.Close()) }()

	survivor, err := store.ReadProject(t.Context(), "survivor")
	must(t, err)
	checkHistory(t, look, projectsTable, history.Project)

	var waiting int

	const query = "SELECT count(*) FROM outbox_messages WHERE published_at IS NULL AND subject LIKE $1"

	must(t, look.QueryRowContext(t.Context(), query, "%."+survivor.ID).Scan(&waiting))

	if waiting != 1 {
		t.Fatalf("%d events wait for %s, want 1", waiting, survivor.ID)
	}
}
