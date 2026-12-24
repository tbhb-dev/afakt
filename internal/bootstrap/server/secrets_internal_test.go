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
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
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

		if strings.Count(logged.String(), "AFAKT_POSTGRES_DIRECT_URL") != warnings {
			t.Errorf("direct %q: log %s", directURL, &logged)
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
	service := secrets.New(nil, nil, nil, noLock{memoryLock{}}, slog.Default(), defaultDeployment)

	_, err := service.GrantModelRequests(t.Context(), "id", "launch")
	if !errors.Is(err, port.ErrSecretStoreUnavailable) {
		t.Fatalf("GrantModelRequests() = %v, want unavailable", err)
	}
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

	orphanKey := port.SecretKey(defaultDeployment, orphan, 1)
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
