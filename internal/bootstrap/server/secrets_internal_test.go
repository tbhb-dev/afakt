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

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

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

	err = Run(t.Context(), slog.New(slog.DiscardHandler), cfg)
	if !errors.Is(err, port.ErrServerRunning) {
		t.Fatalf("Run() = %v, want ErrServerRunning", err)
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
	cfg.PostgresURL = direct + " " + pooler // The pooler's keys win.

	for directURL, warnings := range map[string]int{"": 1, direct: 0} {
		cfg.PostgresDirectURL = directURL
		ctx, stop := context.WithCancel(t.Context())
		reader, writer := io.Pipe()
		done := make(chan error, 1)

		go func() {
			done <- Run(ctx, slog.New(slog.NewTextHandler(writer, nil)), cfg)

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

		if directURL != "" {
			err := Run(t.Context(), slog.New(slog.DiscardHandler), cfg)
			if !errors.Is(err, port.ErrServerRunning) {
				t.Errorf("second Run() = %v, want ErrServerRunning", err)
			}
		}

		stop()
		requireOK(t, <-done)
	}
}

func TestNoLockMeansUnavailable(t *testing.T) {
	t.Parallel()

	// With no database and no store, the service has to answer before either.
	service := secrets.New(nil, nil, nil, noLock{memoryLock{}}, slog.Default(), "")

	_, err := service.GrantModelRequests(t.Context(), "id", "launch")
	if !errors.Is(err, port.ErrSecretStoreUnavailable) {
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
	orphan := secret.NewID(time.Now())

	var entry secret.AuditEntry

	entry.Event, entry.SecretID, entry.Version, entry.Actor = secret.Created, orphan, 1, "uid:1000"
	requireOK(t, store.AppendSecretAudit(t.Context(), entry))

	orphanKey := port.SecretKey(deploymentOf(t, store), orphan, 1)
	requireOK(t, values.Put(t.Context(), orphanKey, []byte(value)))
	_, err = startSecrets(t.Context(), log, store, &lock, values)
	requireOK(t, err)

	keys, err := values.List(t.Context(), "")
	requireOK(t, err)

	if len(keys) != 0 {
		t.Fatalf("keys = %v, want none", keys)
	}

	values.Fail(port.ErrSecretStoreUnavailable)
	_, err = startSecrets(t.Context(), log, store, &lock, values)
	requireOK(t, err)

	values.Fail(nil)

	lock.err = port.ErrServerLockLost

	_, err = startSecrets(t.Context(), log, store, &lock, values)
	if !errors.Is(err, port.ErrServerLockLost) {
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

		lock, err := lockServer(t.Context(), log, cfg)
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

	folder := t.TempDir()
	store, err := openStore(t.Context(), folder)
	requireOK(t, err)
	t.Cleanup(func() { _ = store.Close() })

	database := storetest.OpenSQL(t, "sqlite", filepath.Join(folder, "server.db"))
	_, err = database.ExecContext(t.Context(), "DELETE FROM deployments")
	requireOK(t, err)

	var logs bytes.Buffer

	log := slog.New(slog.NewTextHandler(&logs, nil))
	service, err := startSecrets(
		t.Context(), log, store, &fakeLock{nil}, secretstoretest.NewFake(0),
	)

	if service == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	_, err = service.GrantForProfile(t.Context(), secret.NewID(time.Now()))
	if !errors.Is(err, port.ErrSecretStoreUnavailable) ||
		!strings.Contains(logs.String(), "read deployment ID") {
		t.Errorf("without an ID: %v, log %s", err, &logs)
	}
}

func TestWatchLockStopsIdleServer(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	lock := &fakeLock{port.ErrServerLockLost}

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

	if !errors.Is(lockErr(), port.ErrServerLockLost) {
		t.Fatalf("lockErr() = %v, want ErrServerLockLost", lockErr())
	}
}
