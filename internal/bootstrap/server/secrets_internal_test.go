// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// nothingListens is the address of a database that refuses every connection.
const nothingListens = "postgres://127.0.0.1:1/db"

type fakeLock struct{ err error }

func (l *fakeLock) Held(context.Context) error { return l.err }

func (*fakeLock) Release() error { return nil }

func TestSecondServerRefused(t *testing.T) {
	t.Parallel()

	storeDir := t.TempDir()
	held, err := sqlite.LockServer(filepath.Join(storeDir, "server.db"))
	requireOK(t, err)
	t.Cleanup(func() { _ = held.Release() })

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = storeDir

	err = tryStart(t, cfg)
	if !errors.Is(err, ownership.ErrServerRunning) {
		t.Fatalf("Run() = %v, want ErrServerRunning", err)
	}
}

// tryStart returns why a server can't start. One that starts anyway ends soon, and with
// the built-in database at once.
func tryStart(t *testing.T, cfg config.Config) error {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	if cfg.PostgresURL == "" {
		cancel()
	}

	return Run(nil)(ctx, slog.New(slog.DiscardHandler), cfg)
}

// lockModel knows which folders have a server.
type lockModel struct{ held map[string]port.ServerLock }

// take stands for the start of a whole server, whose Temporal service would never end.
//
//nolint:ireturn // As lockFolder.
func (lockModel) take(run *rapid.T, cfg config.Config) port.ServerLock {
	lock, err := lockFolder(run.Context(), slog.New(slog.DiscardHandler), cfg)
	if err != nil {
		run.Fatalf("a free folder: %v", err)

		return memoryLock{} // For the nil analyzer.
	}

	return lock
}

// change starts a server on a free folder, or stops the one that has it.
func (m lockModel) change(run *rapid.T, cfg config.Config) {
	lock := m.held[cfg.Folders.Store]
	if lock == nil {
		m.held[cfg.Folders.Store] = m.take(run, cfg)

		return
	}

	err := errors.Join(lock.Release(), m.take(run, cfg).Release())
	if err != nil {
		run.Fatal(err)
	}

	delete(m.held, cfg.Folders.Store)
}

// try starts a server that can't run: another one has the folder, or its own database is
// away.
func (m lockModel) try(t *testing.T, run *rapid.T, cfg config.Config) {
	t.Helper()

	if m.held[cfg.Folders.Store] != nil {
		err := tryStart(t, cfg)
		if !errors.Is(err, ownership.ErrServerRunning) {
			run.Fatalf("a second server: %v, want ErrServerRunning", err)
		}

		return
	}

	cfg.PostgresURL = nothingListens

	err := tryStart(t, cfg)
	if err == nil || !strings.Contains(err.Error(), "AFAKT_POSTGRES_URL") {
		run.Fatalf("no database for a free folder: %v", err)
	}

	err = m.take(run, cfg).Release()
	if err != nil {
		run.Fatal(err)
	}
}

// Whatever happened before, a folder has one server at most, whichever databases the
// servers have. A free folder is there for the next server at the first try, even right
// after a stop or a failed start, and whoever has the other one.
func TestOneServerPerFolder(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		folders, cfg := []string{t.TempDir(), t.TempDir()}, listenerConfig("127.0.0.1", "")
		model := lockModel{map[string]port.ServerLock{}}

		defer func() {
			for _, lock := range model.held {
				_ = lock.Release()
			}
		}()

		for range rapid.IntRange(1, 20).Draw(run, "steps") {
			cfg.Folders.Store = rapid.SampledFrom(folders).Draw(run, "folder")
			cfg.PostgresURL = rapid.SampledFrom([]string{"", nothingListens}).Draw(run, "database")

			if rapid.Bool().Draw(run, "change") {
				model.change(run, cfg)
			} else {
				model.try(t, run, cfg)
			}
		}
	})
}

// checkRefused expects no second server on the folder of cfg, nor on its database if the
// first server could lock that.
func checkRefused(t *testing.T, cfg config.Config) {
	t.Helper()

	builtIn, other := cfg, cfg
	builtIn.PostgresURL, builtIn.PostgresDirectURL = "", ""
	other.Folders.Store = t.TempDir()

	err := tryStart(t, builtIn)
	if !errors.Is(err, ownership.ErrServerRunning) {
		t.Errorf("same folder: %v, want ErrServerRunning", err)
	}

	if cfg.PostgresDirectURL == "" {
		return
	}

	err = tryStart(t, other)
	if !errors.Is(err, ownership.ErrServerRunning) {
		t.Errorf("same database: %v, want ErrServerRunning", err)
	}
}

// CI runs this beside the store contracts. The server takes the database it's
// given, so it can't share theirs.
func TestPooledStart(t *testing.T) {
	t.Parallel()

	direct, pooler := os.Getenv("AFAKT_TEST_SERVER_POSTGRES"), os.Getenv("AFAKT_TEST_PGBOUNCER")
	if direct == "" || pooler == "" {
		t.Skip("set AFAKT_TEST_SERVER_POSTGRES and AFAKT_TEST_PGBOUNCER")
	}

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Link = filepath.Join(socketFolder(t), "link.sock")
	cfg.Folders.Store = t.TempDir()
	cfg.PostgresURL = direct + " " + pooler // The pooler's keys win.

	for directURL, warnings := range map[string]int{"": 1, direct: 0} {
		cfg.PostgresDirectURL = directURL
		ctx, stop := context.WithCancel(t.Context())
		reader, writer := io.Pipe()
		done := make(chan error, 1)

		go func() {
			done <- Run(nil)(ctx, slog.New(slog.NewTextHandler(writer, nil)), cfg)

			_ = writer.Close()
		}()

		var logged strings.Builder

		for lines := bufio.NewScanner(reader); !strings.Contains(logged.String(), "msg=listening"); {
			if !lines.Scan() {
				t.Fatalf("Run() = %v, log %s", <-done, &logged)
			}

			logged.WriteString(lines.Text() + "\n")
		}

		go func() { _, _ = io.Copy(io.Discard, reader) }()

		// Without the lock, there's a warning and no socket for model requests.
		links, _ := filepath.Glob(cfg.Folders.Link)
		got := [2]int{strings.Count(logged.String(), "AFAKT_POSTGRES_DIRECT_URL"), len(links)}

		if got != [2]int{warnings, 1 - warnings} {
			t.Errorf("direct %q: %d warnings and sockets, log %s", directURL, got, &logged)
		}

		checkRefused(t, cfg)
		stop()
		requireOK(t, <-done)
	}
}

func TestNoLockMeansUnavailable(t *testing.T) {
	t.Parallel()

	// With no database and no store, the service has to answer before either.
	service := secrets.New(nil, nil, nil, noLock{memoryLock{}}, slog.Default(), "")

	_, err := service.GrantModelRequests(t.Context(), "id", "launch")
	if !errors.Is(err, secret.ErrSecretStoreUnavailable) {
		t.Fatalf("GrantModelRequests() = %v, want unavailable", err)
	}
}

func deploymentOf(t *testing.T, store sqlite.Store) string {
	t.Helper()

	deployment, err := store.DeploymentID(t.Context())
	requireOK(t, err)

	return deployment
}

func TestStartSecretsUsesAuditTable(t *testing.T) {
	t.Parallel()

	const value = "made-up-value-7c31"

	store, err := openStore(t.Context(), t.TempDir())
	requireOK(t, err)
	t.Cleanup(func() { _ = store.Close() })

	var lock fakeLock

	values, logs := secretstoretest.NewFake(0), &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))

	// Simulate a crash after audit + Put, before InsertSecret.
	orphan := secret.NewID(time.Now(), idbytes.New())

	var entry secret.AuditEntry

	entry.Event, entry.SecretID, entry.Version, entry.Actor = secret.Created, orphan, 1, "uid:1000"
	requireOK(t, store.AppendSecretAudit(t.Context(), entry))

	orphanKey := secret.Key(deploymentOf(t, store), orphan, 1)
	_, err = values.Put(t.Context(), orphanKey, []byte(value))
	requireOK(t, err)
	_, err = startSecrets(t.Context(), log, store, &lock, values)
	requireOK(t, err)

	keys, err := values.List(t.Context(), "")
	requireOK(t, err)

	if len(keys) != 0 {
		t.Fatalf("keys = %v, want none", keys)
	}

	values.Fail(secret.ErrSecretStoreUnavailable)
	_, err = startSecrets(t.Context(), log, store, &lock, values)
	requireOK(t, err)

	values.Fail(nil)

	lock.err = ownership.ErrServerLockLost

	_, err = startSecrets(t.Context(), log, store, &lock, values)
	if !errors.Is(err, ownership.ErrServerLockLost) {
		t.Fatalf("startSecrets(lost) = %v, want ErrServerLockLost", err)
	}

	if strings.Contains(logs.String(), value) {
		t.Errorf("logs contain secret value: %s", logs.String())
	}
}

// restart creates a secret in a server's database in state, closes everything,
// and looks for the record in the database that the next start opens.
func restart(t *testing.T, state string) {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = state
	log, values := slog.New(slog.DiscardHandler), secretstoretest.NewFake(0)
	// serve runs use against what one start of the server has, then stops it.
	serve := func(use func(sqlite.Store, *secrets.Service)) {
		t.Helper()

		lock, err := lockFolder(t.Context(), log, cfg)
		requireOK(t, err)

		defer func() { requireOK(t, lock.Release()) }()

		store, err := openStore(t.Context(), state)
		requireOK(t, err)

		defer func() { requireOK(t, store.Close()) }()

		service, err := startSecrets(t.Context(), log, store, lock, values)
		if service == nil {
			t.Fatal(err)
		}

		use(store, service)
	}

	var record secret.Secret

	record.ProjectID, record.Name = "project_01kc000000e008000000000001", "made-up"
	record.Type, record.Expiry = secret.ClaudeCodeOAuthToken, secret.ExpiryUnknown

	serve(func(_ sqlite.Store, service *secrets.Service) {
		var err error

		record, err = service.Create(t.Context(), "uid:1000", record, []byte("made-up-value-41d2"))
		requireOK(t, err)
	})
	serve(func(store sqlite.Store, _ *secrets.Service) {
		kept, err := store.ReadSecret(t.Context(), record.ID)
		if err != nil || kept.Name != "made-up" {
			t.Errorf("after a restart: %+v, %v", kept, err)
		}
	})

	keys, err := values.List(t.Context(), "")
	if err != nil || len(keys) != 1 {
		t.Errorf("values after a restart: %v, %v", keys, err)
	}

	_, err = os.Stat(filepath.Join(state, "server.db"))
	requireOK(t, err)
}

func TestSecretSurvivesRestart(t *testing.T) {
	t.Parallel()

	restart(t, t.TempDir())
}

// Two servers of one person have a database each, and one keychain.
func TestServersShareStore(t *testing.T) {
	t.Parallel()

	values, folders := secretstoretest.NewFake(0), []string{t.TempDir(), t.TempDir()}
	start := func(folder string) (*secrets.Service, string) {
		t.Helper()

		store, err := openStore(t.Context(), folder)
		requireOK(t, err)
		t.Cleanup(func() { _ = store.Close() })

		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))
		service, err := startSecrets(t.Context(), log, store, &fakeLock{nil}, values)
		requireOK(t, err)

		return service, logs.String()
	}

	first, _ := start(folders[0])
	identifier := createSecrets(t, first, "first")["first"]
	before, _ := values.List(t.Context(), "")

	_, logged := start(folders[1])
	after, _ := values.List(t.Context(), "")

	if logged != "" || len(before) != 1 || !slices.Equal(before, after) {
		t.Errorf("the second server logged %q, and made %v of %v", logged, after, before)
	}

	first, _ = start(folders[0])

	grant, err := first.GrantForProfile(t.Context(), identifier)
	requireOK(t, err)

	if string(grant.Value()) != routeValue {
		t.Errorf("the first server read %q, want %q", grant.Value(), routeValue)
	}
}

func TestNoDeploymentID(t *testing.T) {
	t.Parallel()

	store, err := openStore(t.Context(), "")
	requireOK(t, err)
	requireOK(t, store.Close()) // So that the server can't read the ID.

	var logs bytes.Buffer

	log := slog.New(slog.NewTextHandler(&logs, nil))
	service, err := startSecrets(
		t.Context(), log, store, &fakeLock{nil}, secretstoretest.NewFake(0),
	)

	if service == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	_, err = service.GrantForProfile(t.Context(), secret.NewID(time.Now(), idbytes.New()))
	if !errors.Is(err, secret.ErrSecretStoreUnavailable) ||
		!strings.Contains(logs.String(), "read deployment ID") {
		t.Errorf("without an ID: %v, log %s", err, &logs)
	}
}

func TestWatchLockStopsIdleServer(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	lock := &fakeLock{ownership.ErrServerLockLost}

	stop, lockErr := watchLock(
		t.Context(), cancel, lock, 10*time.Millisecond, slog.New(slog.DiscardHandler),
	)
	defer stop()

	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("watchdog did not cancel server after lock loss")
	}

	stop()

	if !errors.Is(lockErr(), ownership.ErrServerLockLost) {
		t.Fatalf("lockErr() = %v, want ErrServerLockLost", lockErr())
	}
}
