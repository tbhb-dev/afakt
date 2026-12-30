// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/history"
)

const latestMigration = 43

const defaultProject = "project_01kc000000e008000000000001"

// failure is the whole error: the file, then the database's reason, and no SQL.
var failure = regexp.MustCompile(
	`^[a-z: ]+: migrate database: 0011_create_llm_profiles\.up\.sql: [A-Za-z: ]+` +
		`"?llm_profiles_secret_id_idx"? already exists \([A-Z0-9 ]+\)$`,
)

// EmptyDatabase creates a database and returns how to open a store on it, with
// a second connection to look at what the store left.
type EmptyDatabase func(t *testing.T) (open func() error, database *sql.DB)

// Migrations checks that opening records each migration once, and that a failed
// one leaves nothing behind, so that a later open works.
func Migrations(t *testing.T, migrations fs.FS, empty EmptyDatabase) {
	t.Helper()

	t.Run("numbers the files without gaps", func(t *testing.T) {
		t.Parallel()

		checkNumbers(t, migrations)
	})

	t.Run("records each migration once", func(t *testing.T) {
		t.Parallel()

		open, database := empty(t)
		// A second run of any migration would fail: none tolerates its own work.
		for range 2 {
			must(t, open())
			checkRecord(t, database)
		}

		var project string

		must(t, database.QueryRowContext(t.Context(), "SELECT name FROM projects").Scan(&project))

		if project != "default" {
			t.Errorf("first project: got %q, want default", project)
		}
	})

	t.Run("tries a failed migration again", func(t *testing.T) {
		t.Parallel()

		open, database := empty(t)
		// The migration creates its table, then finds its index's name taken.
		execute(t, database, "CREATE TABLE blocker (id integer)")

		const index = "CREATE INDEX llm_profiles_secret_id_idx ON blocker (id)"

		execute(t, database, index)

		err := open()
		if err == nil || !failure.MatchString(err.Error()) {
			t.Fatalf("got %v, want an error like %s", err, failure)
		}

		// The files before it worked, and don't stay either.
		for _, table := range []string{"schema_migrations", "projects", "llm_profiles"} {
			checkAbsent(t, database, table)
		}

		execute(t, database, "DROP TABLE blocker")
		must(t, open())
		checkRecord(t, database)
	})

	checkEarlierDatabases(t, migrations, empty)
}

// checkEarlierDatabases opens the databases of earlier versions.
func checkEarlierDatabases(t *testing.T, migrations fs.FS, empty EmptyDatabase) {
	t.Helper()

	for name, check := range map[string]earlierDatabase{
		"keeps the LLM profiles through the namespaces of starts": checkProfilesStay,
		"drops the unused tables with their rows":                 checkUnusedTables,
		"gives the projects that were there a history and events": checkProjectsRecorded,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			open, database := empty(t)
			check(t, migrations, open, database)
		})
	}
}

// earlierDatabase checks what becomes of the database of an earlier version.
type earlierDatabase func(t *testing.T, migrations fs.FS, open func() error, database *sql.DB)

// checkProfilesStay starts with the database of the version before starts had
// namespaces, with a secret and a profile that uses it.
func checkProfilesStay(
	t *testing.T, migrations fs.FS, open func() error, database *sql.DB,
) {
	t.Helper()

	const before, record = 25, "01980000-0000-7000-8000-000000000002"

	MigrateTo(t, migrations, before, database)
	execute(t, database, fmt.Sprintf(`
		INSERT INTO secrets (id, project_id, name, type, state, version, expiry)
		SELECT '%[1]s', id, 'sign-in', 'codex-login', 'ready', 1, 'none' FROM projects;
		INSERT INTO llm_profiles (id, project_id, provider, name, secret_id)
		SELECT '%[1]s', id, 'codex', 'mine', '%[1]s' FROM projects;
		INSERT INTO workload_content (id, project_id, object_name, kind, size, digest, state,
			created_at, write_until)
		SELECT '%[1]s', id, 'input', 'input', 0, 'sha256:%[2]s', 'writing',
			'2026-12-01T00:00:00.000000Z', '2026-12-01T00:05:00.000000Z' FROM projects;`,
		record, digest))

	must(t, open())
	checkRecord(t, database)
	must(t, database.QueryRowContext(t.Context(), `SELECT 1 FROM llm_profiles p
		JOIN secrets s ON s.id=p.secret_id WHERE p.name='mine' AND s.name='sign-in'`).Scan(new(int)))
}

// checkUnusedTables starts with the database of a version that still wrote to the tables.
func checkUnusedTables(
	t *testing.T, migrations fs.FS, open func() error, database *sql.DB,
) {
	t.Helper()

	const before, record = 18, "01980000-0000-7000-8000-000000000001"

	MigrateTo(t, migrations, before, database)
	execute(t, database, fmt.Sprintf(`
		INSERT INTO workspaces (id, project_id, disk_key_id, spec_document)
		SELECT '%[1]s', id, 'key', '{}' FROM projects;
		INSERT INTO workloads (id, project_id, type, workspace_id, spec_document, status_document)
		SELECT '%[1]s', id, 'job', '%[1]s', '{}', '{}' FROM projects;
		INSERT INTO workload_execs (id, workload_id, container, state, spec_document)
		VALUES ('%[1]s', '%[1]s', 'workload', 'running', '{}');`, record))

	must(t, open())
	checkRecord(t, database)

	// The new table of workloads starts empty.
	must(t, database.QueryRowContext(t.Context(),
		"SELECT 1 WHERE NOT EXISTS (SELECT 1 FROM workloads)").Scan(new(int)))

	for _, table := range []string{"workspaces", "workload_execs", "idempotency_keys"} {
		checkAbsent(t, database, table)
	}
}

// checkProjectsRecorded starts with the database of the version before projects
// had a history, with the default project and another one. It names both, so
// that a lost one fails.
func checkProjectsRecorded(
	t *testing.T, migrations fs.FS, open func() error, database *sql.DB,
) {
	t.Helper()

	const before = 28

	MigrateTo(t, migrations, before, database)

	var stored string

	must(t, database.QueryRowContext(t.Context(), "SELECT id FROM projects").Scan(&stored))

	postgres := !strings.HasPrefix(stored, "project_")
	// The default project's ID, with another last digit.
	other := "project_01kc000000e008000000000002"

	if postgres {
		// Every digit of this UUID counts in the public ID that the migration writes.
		other = "fedcba98-7654-7321-8fed-cba987654321"
	}

	const add = "INSERT INTO projects (id, name) VALUES ('%s', '%s')"

	execute(t, database, fmt.Sprintf(add, other, otherName))
	must(t, open())
	checkRecord(t, database)

	standard := databaseKey(t, postgres)("project", defaultProject)

	for name, key := range map[string]string{standardName: standard, otherName: other} {
		var fields string

		const query = `SELECT r.changed_fields FROM projects p
			JOIN record_revisions r ON r.record_id=p.id WHERE p.id=$1 AND p.name=$2`

		must(t, database.QueryRowContext(t.Context(), query, key, name).Scan(&fields))

		if got, want := strings.ReplaceAll(fields, " ", ""), `{"name":"`+name+`"}`; got != want {
			t.Errorf("first revision of %s: %s, want %s", name, got, want)
		}
	}

	checkHistory(t, database, projectsTable, history.Project)
}

// MigrateTo gives an empty database only the first migrations, as an earlier afakt did.
func MigrateTo(t *testing.T, migrations fs.FS, version int, database *sql.DB) {
	t.Helper()

	files, err := fs.Glob(migrations, "migrations/*")
	must(t, err)

	for index, file := range files {
		if index == version {
			break
		}

		data, err := fs.ReadFile(migrations, file)
		must(t, err)
		execute(t, database, string(data))
	}

	execute(t, database, fmt.Sprintf(`
		CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL);
		INSERT INTO schema_migrations VALUES (%d, false);`, version))
}

type connection interface {
	Connected(ctx context.Context) bool
	Close() error
}

// Connected closes a store, and expects it to say that its database is gone.
func Connected(t *testing.T, store connection) {
	t.Helper()

	before := store.Connected(t.Context())
	must(t, store.Close())

	if after := store.Connected(t.Context()); !before || after {
		t.Fatalf("Connected() = %t while open, %t once closed", before, after)
	}
}

// OpenSQL opens a test fixture connection and registers its cleanup.
func OpenSQL(t *testing.T, driver, path string) *sql.DB {
	t.Helper()

	database, err := sql.Open(driver, path)
	must(t, err)

	t.Cleanup(func() { must(t, database.Close()) })

	return database
}

func execute(t *testing.T, database *sql.DB, statement string) {
	t.Helper()

	_, err := database.ExecContext(t.Context(), statement)
	must(t, err)
}

// checkNumbers expects each file's number to be its place, which counts as its
// version.
func checkNumbers(t *testing.T, migrations fs.FS) {
	t.Helper()

	files, err := fs.Glob(migrations, "migrations/*")
	must(t, err)

	for index, file := range files {
		want := fmt.Sprintf("migrations/%04d_", index+1)
		if !strings.HasPrefix(file, want) {
			t.Fatalf("got %s, want %s*", file, want)
		}
	}

	if len(files) != latestMigration {
		t.Fatalf("got %d files, want %d", len(files), latestMigration)
	}
}

func checkRefusal(t *testing.T, err error, want string) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want an error about %q", err, want)
	}
}

// checkRecord expects a database with every migration.
func checkRecord(t *testing.T, database *sql.DB) {
	t.Helper()

	var version int

	const query = "SELECT version FROM schema_migrations"
	must(t, database.QueryRowContext(t.Context(), query).Scan(&version))

	if version != latestMigration {
		t.Fatalf("recorded %d, want %d", version, latestMigration)
	}
}

func checkAbsent(t *testing.T, database *sql.DB, table string) {
	t.Helper()

	// #nosec G202 -- The tests name the tables.
	rows, err := database.QueryContext(t.Context(), "SELECT 1 FROM "+table)
	if err != nil {
		return
	}

	defer func() { must(t, rows.Close()) }()

	must(t, rows.Err())
	t.Fatalf("table %s exists", table)
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
