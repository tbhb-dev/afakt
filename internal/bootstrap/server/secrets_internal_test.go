// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

type fakeLock struct {
	err   error
	after int32
	calls atomic.Int32
}

func (l *fakeLock) Held(context.Context) error {
	if l.after > 0 && l.calls.Add(1) >= l.after {
		return port.ErrServerLockLost
	}

	return l.err
}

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

func TestStartSecretsUsesAuditTable(t *testing.T) {
	t.Parallel()

	const value = "made-up-value-7c31"

	store, err := openStore(t.Context(), t.TempDir())
	requireOK(t, err)
	t.Cleanup(func() { _ = store.Close() })

	var lock fakeLock

	values, logs := secretstoretest.NewFake(0), &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	svc := secrets.New(store, values, store, &lock, log, defaultDeployment)

	var record secret.Secret

	record.ProjectID = "project_01kc000000e008000000000001"
	record.Name, record.Type = "claude", secret.ClaudeCodeOAuthToken
	record.Expiry = secret.ExpiryNone
	kept, err := svc.Create(t.Context(), "uid:1000", record, []byte(value))
	requireOK(t, err)

	// Simulate a crash after audit + Put, before InsertSecret.
	orphan := secret.NewID(time.Now())

	var entry secret.AuditEntry

	entry.Event, entry.SecretID, entry.Version, entry.Actor = secret.Created, orphan, 1, "uid:1000"
	requireOK(t, store.AppendSecretAudit(t.Context(), entry))

	orphanKey := port.SecretKey(defaultDeployment, orphan, 1)
	requireOK(t, values.Put(t.Context(), orphanKey, []byte(value)))
	requireOK(t, startSecrets(t.Context(), log, store, &lock, values))

	keys, err := values.List(t.Context(), "")
	requireOK(t, err)

	if want := port.SecretKey(defaultDeployment, kept.ID, 1); len(keys) != 1 || keys[0] != want {
		t.Fatalf("keys = %v, want [%s]", keys, want)
	}

	values.Fail(port.ErrSecretStoreUnavailable)
	requireOK(t, startSecrets(t.Context(), log, store, &lock, values))

	values.Fail(nil)

	lock.err = port.ErrServerLockLost

	err = startSecrets(t.Context(), log, store, &lock, values)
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

	lock := &fakeLock{err: nil, after: 2, calls: atomic.Int32{}}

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
