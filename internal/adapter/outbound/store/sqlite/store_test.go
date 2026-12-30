// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sqlite_test

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/domain/history"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

func TestStore(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db") + "?_pragma=busy_timeout(5000)&_synchronous=off"
	storetest.WorkerReports(t, openStore(t, path), openStore(t, path), "sqlite", path)

	store := openStore(t, path)
	database := storetest.OpenSQL(t, "sqlite", path+"&_pragma=foreign_keys(1)")

	storetest.WorkerList(t, store, database)
	storetest.WorkerRemoval(t, store, openStore(t, path), database)
	storetest.WorkerRemovalOrders(t, store, database)
	storetest.WorkerChanges(t, store, openStore(t, path), database)
	storetest.Workers(t, database, storetest.SQLiteWorkerColumns)
	storetest.Workloads(t, store, database, false)
	storetest.StartStatus(t, store, database, false)
	storetest.Content(t, store, database, false)
	storetest.Outputs(t, store, database, false)
	storetest.OutputParts(t, store, database, false)
	storetest.Lifecycle(t, store, database, false)
	storetest.Claims(t, store, openStore(t, path), database, false)
	storetest.SecretAudit(t, store, database)
	storetest.Secrets(t, store, openStore(t, path), database)
	storetest.LLMProfiles(t, store, openStore(t, path))

	other := openStore(t, filepath.Join(t.TempDir(), "other.db"))
	storetest.Deployment(t, store, openStore(t, path), other, database)
	storetest.Connected(t, store)
	storetest.BlockedReport(t, openStore(t, path), "sqlite", path)
}

func TestProperties(t *testing.T) {
	t.Parallel()

	path := filepath.Join(
		t.TempDir(),
		"store.db",
	) + "?_pragma=busy_timeout(5000)&_synchronous=off"
	database := storetest.OpenSQL(t, "sqlite", path)
	storetest.Properties(t, openStore(t, path), openStore(t, path), database)
}

// lockServer takes the lock of a server's folder.
//
//nolint:ireturn // The contract takes the lock of any database.
func lockServer(ctx context.Context, folder string) (app.Lock, error) {
	lock, _, err := sqlite.Folder{State: folder, Log: slog.New(slog.DiscardHandler)}.Acquire(ctx)

	return lock, err
}

func TestServerLockHolder(t *testing.T) {
	t.Parallel()

	storetest.HoldServerLock(t, lockServer)
}

func TestServerLock(t *testing.T) {
	t.Parallel()

	storetest.ServerLock(t, lockServer, t.TempDir())
}

// Another name for the same folder or the same database has the same lock, also before
// the database exists.
func TestServerLockSymlink(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	parent, state := filepath.Join(root, "parent"), filepath.Join(root, "real", "state")
	database, other := filepath.Join(state, "server.db"), filepath.Join(root, "other")

	first, err := lockServer(t.Context(), state)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = first.Release() })

	err = errors.Join(
		os.Symlink(filepath.Dir(state), parent),
		os.Mkdir(other, 0o700),
		os.Symlink(database, filepath.Join(other, "server.db")),
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, exists := range []bool{false, true} {
		for _, alias := range []string{filepath.Join(parent, "state"), other} {
			_, err = lockServer(t.Context(), alias)
			if !errors.Is(err, ownership.ErrServerRunning) {
				t.Errorf("Acquire(%s) = %v with the database %t, want ErrServerRunning",
					alias, err, exists)
			}
		}

		err = os.WriteFile(database, nil, 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestNoFolder(t *testing.T) {
	t.Parallel()

	_, err := lockServer(t.Context(), "relative")
	if !errors.Is(err, os.ErrInvalid) || !strings.Contains(err.Error(), "AFAKT_STORAGE_ASSETS") {
		t.Errorf("a relative folder: %v", err)
	}

	// Without a folder, ownership has to come from PostgreSQL.
	lock, path, err := sqlite.Folder{State: "", Log: nil}.Acquire(t.Context())
	if err != nil || lock == nil || path != "" {
		t.Fatalf("no folder: lock %v, path %q, %v", lock, path, err)

		return
	}

	if !errors.Is(lock.Held(t.Context()), secret.ErrSecretStoreUnavailable) {
		t.Error("a missing folder gave the server a lock")
	}

	requireNoError(t, lock.Release())
}

func TestFolder(t *testing.T) {
	t.Parallel()

	folder := sqlite.Folder{
		State: filepath.Join(t.TempDir(), "new", "state"), Log: slog.New(slog.DiscardHandler),
	}

	lock, path, err := folder.Acquire(t.Context())
	if err != nil || lock == nil {
		t.Fatalf("lock %v, %v", lock, err)

		return
	}

	_, err = os.Stat(path)
	if err != nil || filepath.Base(path) != "server.db.lock" {
		t.Errorf("the lock file %q: %v", path, err)
	}

	_, _, err = folder.Acquire(t.Context())
	if err == nil || !strings.Contains(err.Error(), "a second server needs its own") {
		t.Errorf("a second server: %v", err)
	}

	err = lock.Release()
	if err != nil {
		t.Error(err)
	}
}

func TestPermissionWarning(t *testing.T) {
	t.Parallel()

	state := t.TempDir()

	err := os.Chmod(state, 0o755) // #nosec G302 -- Exercise the permission repair.
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(state)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Skipf("no such permissions here: %v", err)
	}

	var logged strings.Builder

	folder := sqlite.Folder{State: state, Log: slog.New(slog.NewJSONHandler(&logged, nil))}

	// The second start has nothing to change.
	for range 2 {
		lock, _, err := folder.Acquire(t.Context())
		if err != nil || lock == nil {
			t.Fatalf("lock %v, %v", lock, err)

			return
		}

		err = lock.Release()
		if err != nil {
			t.Fatal(err)
		}
	}

	const want = `"level":"WARN","msg":"changed a folder's permissions","folder":"database",` +
		`"before":"drwxr-xr-x","after":"drwx------"}` + "\n"

	if got := logged.String(); !strings.HasSuffix(got, want) || strings.Count(got, "\n") != 1 {
		t.Errorf("log: %s", got)
	}
}

var _ error = syscall.Errno(0) // Tells errortype how syscall uses it.

func requireNoError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// The built-in database always needs a folder.
func TestFolderOpen(t *testing.T) {
	t.Parallel()

	state := filepath.Join(t.TempDir(), "new", "state")
	folder := sqlite.Folder{State: state, Log: slog.New(slog.DiscardHandler)}

	lock, _, err := folder.Acquire(t.Context())
	if err != nil || lock == nil {
		t.Fatalf("lock %v, %v", lock, err)

		return
	}

	defer func() { requireNoError(t, lock.Release()) }()

	store, path, err := folder.Open(t.Context())
	requireNoError(t, err)

	want := filepath.Join(state, "server.db")
	if path != want {
		t.Errorf("path %q, want %q", path, want)
	}

	_, err = os.Stat(want)
	requireNoError(t, errors.Join(err, store.Close()))

	_, path, err = sqlite.Folder{State: "", Log: nil}.Open(t.Context())
	if err == nil || path != "" || !strings.Contains(err.Error(), "no folder for its database") {
		t.Errorf("no folder: path %q, %v", path, err)
	}

	file := filepath.Join(t.TempDir(), "file")
	requireNoError(t, os.WriteFile(file, nil, 0o600))

	_, _, err = sqlite.Folder{State: file, Log: nil}.Acquire(t.Context())
	if !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("a file as the folder: %v, want %v", err, syscall.ENOTDIR)
	}
}

func openStore(t *testing.T, path string) sqlite.Store {
	t.Helper()

	store, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		err := store.Close()
		if err != nil {
			t.Error(err)
		}
	})

	return store
}

// openerEnv makes TestOpener open the databases that its input names.
const openerEnv = "AFAKT_TEST_OPENER"

// TestOpener is what TestConcurrentOpen runs in its child processes. In a normal
// run it does nothing.
func TestOpener(t *testing.T) {
	t.Parallel()

	if os.Getenv(openerEnv) == "" {
		return
	}

	for paths := bufio.NewScanner(os.Stdin); paths.Scan(); {
		store, err := sqlite.Open(t.Context(), paths.Text())
		if err == nil {
			err = store.Close()
		}

		fmt.Printf("opened: %v\n", err)
	}
}

// In 30 rounds, two processes open the same new file at once.
func TestConcurrentOpen(t *testing.T) {
	t.Parallel()

	const rounds, processes = 30, 2

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	var (
		inputs  [processes]io.Writer
		answers [processes]*bufio.Reader
	)

	for process := range processes {
		//nolint:gosec // This test's own program.
		child := exec.CommandContext(t.Context(), self, "-test.run=^TestOpener$")
		child.Env = []string{openerEnv + "=true"}

		input, inputErr := child.StdinPipe()
		output, outputErr := child.StdoutPipe()

		err = errors.Join(inputErr, outputErr, child.Start())
		if err != nil {
			t.Fatal(err)
		}

		inputs[process], answers[process] = input, bufio.NewReader(output)

		t.Cleanup(func() { _ = child.Wait() }) // The test's context has ended it.
	}

	for range rounds {
		path := filepath.Join(t.TempDir(), "store.db")

		_, err = io.WriteString(io.MultiWriter(inputs[:]...), path+"\n")
		if err != nil {
			t.Fatal(err)
		}

		for _, answer := range answers {
			line, err := answer.ReadString('\n')
			if line != "opened: <nil>\n" {
				t.Errorf("a process answered %q: %v", line, err)
			}
		}

		openStore(t, path)
	}
}

func TestMigrations(t *testing.T) {
	t.Parallel()

	storetest.Migrations(t, sqlite.Migrations(), func(t *testing.T) (func() error, *sql.DB) {
		t.Helper()

		path := filepath.Join(t.TempDir(), "afakt.db")
		open := func() error {
			store, err := sqlite.Open(t.Context(), path)
			if err != nil {
				return fmt.Errorf("open: %w", err)
			}

			return errors.Join(store.Close())
		}

		return open, storetest.OpenSQL(t, "sqlite", path)
	})
}

// SQLite ends the whole transaction itself after some errors, such as a failed
// write. The trigger stands in for one.
func TestMigrationEndsTransaction(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db")
	database := storetest.OpenSQL(t, "sqlite", path)

	const firstStep = `CREATE TABLE projects (id TEXT PRIMARY KEY, name TEXT, created_at TEXT DEFAULT '');
		CREATE TRIGGER fail BEFORE INSERT ON projects BEGIN SELECT RAISE(ROLLBACK, 'no space'); END;
		CREATE TABLE schema_migrations (version bigint, dirty boolean);
		INSERT INTO schema_migrations VALUES (1, false)`

	_, err := database.ExecContext(t.Context(), firstStep)
	if err != nil {
		t.Fatal(err)
	}

	const want = "open sqlite: migrate database: 0002_insert_default_project.up.sql: " +
		"constraint failed: no space (1811)"

	_, err = sqlite.Open(t.Context(), path)
	if err == nil || err.Error() != want {
		t.Fatalf("got %v, want %s", err, want)
	}

	var record string

	const query = "SELECT version || ' ' || dirty FROM schema_migrations"

	err = database.QueryRowContext(t.Context(), query).Scan(&record)
	if err != nil || record != "1 0" {
		t.Fatalf("recorded %q, want the first step alone: %v", record, err)
	}

	_, err = database.ExecContext(t.Context(), "DROP TRIGGER fail")
	if err != nil {
		t.Fatal(err)
	}

	openStore(t, path)
}

// A database that another connection has locked fails a read as unavailable, and the next
// read after the lock works at once.
func TestDatabaseBusy(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "server.db")
	store := openStore(t, path)
	impatient := openStore(t, path+"?_pragma=busy_timeout(100)")

	other, err := sql.Open("sqlite", path)
	requireNoError(t, err)

	defer func() { requireNoError(t, other.Close()) }()

	locked, err := other.Conn(t.Context())
	requireNoError(t, err)

	_, err = locked.ExecContext(t.Context(), "BEGIN EXCLUSIVE")
	requireNoError(t, err)

	missing := secret.NewID(time.Now(), idbytes.New())
	short, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)

	defer cancel()

	_, err = store.ReadSecret(short, missing)
	if !errors.Is(err, secret.ErrDatabaseUnavailable) {
		t.Errorf("a read of a locked database: %v, want %v", err, secret.ErrDatabaseUnavailable)
	}

	storetest.LockedProfile(t, impatient)

	_, err = locked.ExecContext(t.Context(), "ROLLBACK")
	requireNoError(t, errors.Join(err, locked.Close()))

	_, err = store.ReadSecret(t.Context(), missing)
	if !errors.Is(err, secret.ErrNotFound) {
		t.Errorf("a read after the lock: %v, want %v", err, secret.ErrNotFound)
	}
}

func TestProjects(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db") + "?_pragma=busy_timeout(5000)&_synchronous=off"
	storetest.Projects(t, openStore(t, path), storetest.OpenSQL(t, "sqlite", path), false)
}

func TestProjectProperties(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db") + "?_pragma=busy_timeout(5000)&_synchronous=off"
	database := storetest.OpenSQL(t, "sqlite", path)
	storetest.ProjectProperties(t, openStore(t, path), openStore(t, path), database)
}

func TestRepositories(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db") + "?_pragma=busy_timeout(5000)&_synchronous=off"
	database := storetest.OpenSQL(t, "sqlite", path+"&_pragma=foreign_keys(1)")
	storetest.Repositories(t, openStore(t, path), database, false)
}

func TestRepositoryProperties(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db") + "?_pragma=busy_timeout(5000)&_synchronous=off"
	database := storetest.OpenSQL(t, "sqlite", path)
	storetest.RepositoryProperties(t, openStore(t, path), openStore(t, path), database)
}

func TestHistoryCoverage(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db")
	openStore(t, path)
	storetest.HistoryCoverage(t, storetest.OpenSQL(t, "sqlite", path), false)
}

func TestProjectWriter(t *testing.T) {
	t.Parallel()

	storetest.HoldProject(t, sqlite.Open)
}

// The path has no option, so the store has the server's settings for durability.
func TestProjectSurvives(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "afakt.db")
	storetest.ProjectSurvives(t, sqlite.Open, path, storetest.OpenSQL(t, "sqlite", path))
}

// The event of a new project has the type and the stream of its catalog record.
func TestProjectEventCatalog(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db")
	operator := history.Actor{Kind: history.Operator, ID: ""}
	_, err := openStore(t, path).InsertProject(t.Context(), "cataloged", operator)
	requireNoError(t, err)

	var event, subject string

	const query = `SELECT json_extract(event_document, '$.type'), subject FROM outbox_messages
		WHERE subject LIKE '%.project.%' ORDER BY rowid DESC`

	database := storetest.OpenSQL(t, "sqlite", path)
	requireNoError(t, database.QueryRowContext(t.Context(), query).Scan(&event, &subject))

	record, err := os.ReadFile("../../../../../docs/src/events/project-changed.yaml")
	requireNoError(t, err)

	for _, line := range []string{"x-afakt-event-type: " + event, "x-afakt-event-stream: AFAKT_EVENTS"} {
		if !strings.Contains(string(record), line+"\n") {
			t.Errorf("the catalog record doesn't have %q", line)
		}
	}

	if !strings.HasPrefix(subject, "afakt.events.") {
		t.Errorf("subject %s isn't one of AFAKT_EVENTS", subject)
	}
}
