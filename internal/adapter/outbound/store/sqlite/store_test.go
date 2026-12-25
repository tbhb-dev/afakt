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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/domain/port"
)

func TestStore(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "store.db") + "?_pragma=busy_timeout(5000)&_synchronous=off"
	store := openStore(t, path)
	database := storetest.OpenSQL(t, "sqlite", path+"&_pragma=foreign_keys(1)")

	storetest.Workloads(t, store, openStore(t, path), database, false)
	storetest.Outbox(t, store, openStore(t, path), database, false)
	storetest.SecretAudit(t, store, database)
	storetest.Secrets(t, store, openStore(t, path), database)
	storetest.LLMProfiles(t, store, openStore(t, path))

	other := openStore(t, filepath.Join(t.TempDir(), "other.db"))
	storetest.Deployment(t, store, openStore(t, path), other, database)
	storetest.Connected(t, store)
}

func TestProperties(t *testing.T) {
	t.Parallel()

	path := filepath.Join(
		t.TempDir(),
		"store.db",
	) + "?_pragma=busy_timeout(5000)&_synchronous=off"
	database := storetest.OpenSQL(t, "sqlite", path)
	storetest.Properties(t, openStore(t, path), openStore(t, path), database, false)
}

//nolint:ireturn // The contract takes the port.
func lockServer(_ context.Context, path string) (port.ServerLock, error) {
	return sqlite.LockServer(path) //nolint:wrapcheck // The contract looks at the error.
}

func TestServerLockHolder(t *testing.T) {
	t.Parallel()

	storetest.HoldServerLock(t, lockServer)
}

func TestServerLock(t *testing.T) {
	t.Parallel()

	storetest.ServerLock(t, lockServer, filepath.Join(t.TempDir(), "store.db"))
}

func TestServerLockSymlink(t *testing.T) {
	t.Parallel()

	realDir := filepath.Join(t.TempDir(), "real")
	dirLink := filepath.Join(t.TempDir(), "dir-link")
	fileLink := filepath.Join(t.TempDir(), "file-link.db")
	dbPath := filepath.Join(realDir, "store.db")

	for _, err := range []error{
		os.Mkdir(realDir, 0o700),
		os.Symlink(realDir, dirLink),
		os.Symlink(dbPath, fileLink),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}

	first, err := sqlite.LockServer(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = first.Release() })

	for _, alias := range []string{fileLink, filepath.Join(dirLink, "store.db")} {
		_, err = sqlite.LockServer(alias)
		if !errors.Is(err, port.ErrServerRunning) {
			t.Errorf("LockServer(%s) = %v, want ErrServerRunning", alias, err)
		}
	}

	err = os.WriteFile(dbPath, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = sqlite.LockServer(fileLink)
	if !errors.Is(err, port.ErrServerRunning) {
		t.Errorf("LockServer(existing symlink) = %v, want ErrServerRunning", err)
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

func TestCopy(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	from, target := filepath.Join(folder, "with #1, 100%20"), filepath.Join(folder, "it's new")

	err := sqlite.Copy(t.Context(), from, target)

	files, _ := os.ReadDir(folder)
	if err == nil || strings.Contains(err.Error(), "mode=") || len(files) != 0 {
		t.Errorf("without a database: %v, and it made %v", err, files)
	}

	_, created := storetest.OpenSQL(t, "sqlite", from).
		ExecContext(t.Context(), "CREATE TABLE kept (id integer)")
	copied := sqlite.Copy(t.Context(), from, target)
	_, used := storetest.OpenSQL(t, "sqlite", target).
		ExecContext(t.Context(), "INSERT INTO kept VALUES (1)")

	err = errors.Join(created, copied, used)
	if err != nil {
		t.Fatal(err)
	}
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

	const firstStep = `CREATE TABLE projects (id TEXT PRIMARY KEY, name TEXT);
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
