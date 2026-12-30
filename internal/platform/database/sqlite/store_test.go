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
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

// empty opens one new database, as often as a check wants to.
func empty(t *testing.T) (func(...fs.FS) (*database.DB, error), *sql.DB) {
	t.Helper()

	path := sqlitetest.Path(t)
	open := func(sets ...fs.FS) (*database.DB, error) {
		db, err := sqlite.Open(t.Context(), path, sets...)
		if err != nil {
			return nil, fmt.Errorf("open: %w", err)
		}

		return db, nil
	}

	return open, databasetest.OpenSQL(t, "sqlite", path+"?_pragma=busy_timeout(5000)")
}

func TestMigrations(t *testing.T) {
	t.Parallel()

	databasetest.Migrations(t, empty)
}

func TestTransactions(t *testing.T) {
	t.Parallel()

	databasetest.Transactions(t, empty)
}

func TestValues(t *testing.T) {
	t.Parallel()

	databasetest.Values(t, empty, false)
}

func TestDeployment(t *testing.T) {
	t.Parallel()

	databasetest.Deployment(t, empty)
}

func TestConnected(t *testing.T) {
	t.Parallel()

	databasetest.Connected(t, empty)
}

// openAndClose opens the database at path, which has to work, as one start does.
func openAndClose(t *testing.T, path string, sets ...fs.FS) {
	t.Helper()

	opened, err := sqlite.Open(t.Context(), path, sets...)
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	requireNoError(t, opened.Close())
}

// SQLite's defaults can lose the last commit in a power failure.
func TestDurable(t *testing.T) {
	t.Parallel()

	for option, want := range map[string][2]int{
		"":                  {3, 1}, // EXTRA, and on.
		"?_synchronous=off": {0, 1},
	} {
		opened, err := sqlite.Open(t.Context(), sqlitetest.Path(t)+option)
		if err != nil {
			t.Fatal(err)

			return // For the nil analyzer.
		}

		querier, err := opened.For("mine").Querier(t.Context())
		if err != nil {
			t.Fatal(err)

			return // For the nil analyzer.
		}

		var got [2]int

		const query = "SELECT synchronous, fullfsync FROM pragma_synchronous, pragma_fullfsync"

		err = querier.QueryRowContext(t.Context(), query).Scan(&got[0], &got[1])
		if err != nil || got != want {
			t.Errorf("%q: synchronous and fullfsync are %v, want %v: %v", option, got, want, err)
		}

		requireNoError(t, opened.Close())
	}
}

// lockServer takes the lock of a server's folder.
//
//nolint:ireturn // The shared folder lock checks accept any kind of lock.
func lockServer(ctx context.Context, folder string) (ownership.Lock, error) {
	lock, _, err := sqlite.Folder{State: folder, Log: slog.New(slog.DiscardHandler)}.Acquire(ctx)

	return lock, err
}

func TestServerLockHolder(t *testing.T) {
	t.Parallel()

	databasetest.HoldServerLock(t, lockServer)
}

func TestServerLock(t *testing.T) {
	t.Parallel()

	databasetest.ServerLock(t, lockServer, t.TempDir())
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

	if !errors.Is(lock.Held(t.Context()), ownership.ErrUnavailable) {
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

	err := os.Chmod(state, 0o755) // #nosec G302 -- The test needs an open folder for the repair.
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

	opened, path, err := folder.Open(t.Context())
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	want := filepath.Join(state, "server.db")
	if path != want {
		t.Errorf("path %q, want %q", path, want)
	}

	_, err = os.Stat(want)
	requireNoError(t, errors.Join(err, opened.Close()))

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

// A database that can't open names its file.
func TestFolderBroken(t *testing.T) {
	t.Parallel()

	broken := sqlite.Folder{State: filepath.Join(t.TempDir(), "none"), Log: nil}

	_, _, err := broken.Open(t.Context())
	if err == nil || !strings.HasPrefix(err.Error(), "open database "+broken.State) {
		t.Errorf("a folder that isn't there: %v", err)
	}
}

// openerEnv makes TestOpener open the databases that its input names.
const openerEnv = "AFAKT_TEST_OPENER"

// slowSet has a migration that takes a moment, so that a second process would
// run it too without a lock.
func slowSet() fs.FS {
	const slow = `CREATE TABLE slow AS WITH RECURSIVE numbers (i) AS
		(SELECT 1 UNION ALL SELECT i + 1 FROM numbers WHERE i < 100000)
		SELECT count(*) AS total FROM numbers;`

	return databasetest.Set(20990101000001, "count_slowly", slow, slow)
}

// TestOpener is what TestConcurrentOpen runs in its child processes. In a normal
// run it does nothing.
func TestOpener(t *testing.T) {
	t.Parallel()

	if os.Getenv(openerEnv) == "" {
		return
	}

	for paths := bufio.NewScanner(os.Stdin); paths.Scan(); {
		db, err := sqlite.Open(t.Context(), paths.Text(), slowSet())
		if err == nil {
			err = db.Close()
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
		//nolint:gosec // Two children of this test binary open one database.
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

		openAndClose(t, path, slowSet())
	}
}

// SQLite ends the whole transaction itself after some errors, such as a failed
// write. The trigger stands in for one.
func TestMigrationEndsTransaction(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db")
	openAndClose(t, path)

	database := databasetest.OpenSQL(t, "sqlite", path)

	const trigger = `CREATE TABLE others (id TEXT PRIMARY KEY);
		CREATE TRIGGER fail BEFORE INSERT ON others BEGIN SELECT RAISE(ROLLBACK, 'no space'); END`

	_, err := database.ExecContext(t.Context(), trigger)
	if err != nil {
		t.Fatal(err)
	}

	const want = "open sqlite: migrate database: 20990101000001_insert_other.sql: " +
		"constraint failed: no space (1811)"

	const insert = "INSERT INTO others (id) VALUES ('a');"

	set := databasetest.Set(20990101000001, "insert_other", insert, insert)

	_, err = sqlite.Open(t.Context(), path, set)
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("got %v, want %s", err, want)
	}

	var applied int

	const query = "SELECT count(*) FROM goose_db_version WHERE version_id > 0"

	err = database.QueryRowContext(t.Context(), query).Scan(&applied)
	if err != nil || applied != 1 {
		t.Fatalf("recorded %d files, want the database's own alone: %v", applied, err)
	}

	_, err = database.ExecContext(t.Context(), "DROP TRIGGER fail")
	if err != nil {
		t.Fatal(err)
	}

	openAndClose(t, path, set)
}

// Another process migrates the database, and this one is stopped as it waits.
func TestStopWhileWaitingToMigrate(t *testing.T) {
	t.Parallel()

	path := sqlitetest.Path(t)
	beside := path + ".migrate.lock"

	err := atomicfile.Create(beside)
	if err != nil {
		t.Fatal(err)
	}

	holder, err := files.TryLock(beside, files.Exclusive)
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	defer func() { requireNoError(t, holder.Unlock()) }()

	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()

	_, err = sqlite.Open(ctx, path)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want %v", err, context.DeadlineExceeded)
	}
}
