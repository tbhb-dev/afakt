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
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// nothingListens is the address of a database that refuses every connection.
const nothingListens = "postgres://127.0.0.1:1/db"

type fakeLock struct{ err error }

func (l *fakeLock) Held(context.Context) error { return l.err }

func (*fakeLock) Release() error { return nil }

// folderLock takes the lock of the folder as the server does.
//
//nolint:ireturn // As Acquire, which gives an app.Lock.
func folderLock(ctx context.Context, cfg config.Config) (app.Lock, error) {
	folder := sqlite.Folder{State: cfg.Folders.Store, Log: slog.New(slog.DiscardHandler)}
	lock, _, err := folder.Acquire(ctx)

	return lock, err //nolint:wrapcheck // The tests look at the error.
}

func TestSecondServerRefused(t *testing.T) {
	t.Parallel()

	storeDir := t.TempDir()
	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = storeDir

	held, err := folderLock(t.Context(), cfg)
	requireOK(t, err)
	t.Cleanup(func() { _ = held.Release() })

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
type lockModel struct{ held map[string]app.Lock }

// take stands for the start of a whole server, whose Temporal service would never end.
//
//nolint:ireturn // As folderLock.
func (lockModel) take(run *rapid.T, cfg config.Config) app.Lock {
	lock, err := folderLock(run.Context(), cfg)
	if err != nil {
		run.Fatalf("a free folder: %v", err)

		return app.Unavailable{} // For the nil analyzer.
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
		model := lockModel{map[string]app.Lock{}}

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
	service := secrets.New(nil, nil, nil, app.Unavailable{}, slog.Default(), "")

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

// soleHold is what a server holds whose folder no test looks at.
func soleHold(lock app.Lock) app.Hold { return app.Hold{Lock: lock, Path: "", Sole: true} }

func TestStartSecretsUsesAuditTable(t *testing.T) {
	t.Parallel()

	const value = "made-up-value-7c31"

	store, _, err := sqlite.Folder{State: t.TempDir(), Log: nil}.Open(t.Context())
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
	_, err = startSecrets(t.Context(), log, store, soleHold(&lock), values)
	requireOK(t, err)

	keys, err := values.List(t.Context(), "")
	requireOK(t, err)

	if len(keys) != 0 {
		t.Fatalf("keys = %v, want none", keys)
	}

	values.Fail(secret.ErrSecretStoreUnavailable)
	_, err = startSecrets(t.Context(), log, store, soleHold(&lock), values)
	requireOK(t, err)

	values.Fail(nil)

	lock.err = ownership.ErrServerLockLost

	_, err = startSecrets(t.Context(), log, store, soleHold(&lock), values)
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

		lock, err := folderLock(t.Context(), cfg)
		requireOK(t, err)

		defer func() { requireOK(t, lock.Release()) }()

		store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
		requireOK(t, err)

		defer func() { requireOK(t, store.Close()) }()

		service, err := startSecrets(
			t.Context(), log, store, soleHold(lock), values,
		)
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

		store, _, err := sqlite.Folder{State: folder, Log: nil}.Open(t.Context())
		requireOK(t, err)
		t.Cleanup(func() { _ = store.Close() })

		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))
		service, err := startSecrets(
			t.Context(), log, store, soleHold(&fakeLock{nil}), values,
		)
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

	store, _, err := sqlite.Folder{State: "", Log: nil}.Open(t.Context())
	requireOK(t, err)
	requireOK(t, store.Close()) // So that the server can't read the ID.

	var logs bytes.Buffer

	log := slog.New(slog.NewTextHandler(&logs, nil))
	service, err := startSecrets(
		t.Context(), log, store, soleHold(&fakeLock{nil}),
		secretstoretest.NewFake(0),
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

// losableLock is a server's lock until the test sets lost.
type losableLock struct{ lost atomic.Bool }

func (l *losableLock) Held(context.Context) error {
	if l.lost.Load() {
		return ownership.ErrServerLockLost
	}

	return nil
}

func (*losableLock) Release() error { return nil }

// cancelledStore saves its one value until the server gives the save up. That takes a
// moment, and gaveUp says that it's over.
type cancelledStore struct {
	*secretstoretest.Fake

	started chan struct{}
	gaveUp  *atomic.Bool
}

func (s cancelledStore) Put(
	ctx context.Context, _ string, _ []byte,
) (<-chan struct{}, error) {
	close(s.started)

	select {
	case <-ctx.Done():
		<-time.After(saveMargin)
		s.gaveUp.Store(true)
	case <-time.After(3 * lockCheckInterval): // Only a test that fails waits for this.
	}

	return nil, secret.ErrSecretStoreUnavailable
}

// saveRenewal starts a server that holds lock, and returns once the server saves the
// renewal of a sign-in. The function that it returns stops the server.
func saveRenewal(
	t *testing.T, lock app.Lock, fake *secretstoretest.Fake, values cancelledStore,
) (func(), <-chan error) {
	t.Helper()

	state := stateFolder(t)
	soon, later := time.Now().Add(2*time.Minute), time.Now().Add(time.Hour)
	createUnifiedAgy(t, state, fake, unifiedAgyJSON("old", "old", soon))

	released := make(chan struct{})
	close(released)

	providers := secretProviders()
	providers[secret.AgyLogin] = &fakeAgyRefresher{
		next:  unifiedAgyJSON("new", "new", later),
		calls: atomic.Int64{}, started: make(chan struct{}), once: sync.Once{}, release: released,
	}

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store, cfg.Folders.Link = state, filepath.Join(state, "link.sock")
	addresses, done := make(chan string, 1), make(chan error, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(t.Output(), nil), addresses})
	ctx, stop := context.WithCancel(t.Context())
	lockFile := filepath.Join(state, "server.db.lock")
	requireOK(t, os.WriteFile(lockFile, nil, 0o600))

	hold := app.Hold{Lock: lock, Path: lockFile, Sole: true}

	open := sqlite.Folder{State: state, Log: nil}.Open

	go func() {
		done <- runLocked(ctx, log, cfg, hold, open, values, providers, provider(), nil)
	}()

	select {
	case <-addresses:
	case err := <-done:
		t.Fatal(err)
	}

	link := llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, cfg.Folders.Link)
	}, "workload", "agy:try", func(context.Context) {})

	// The server ends before this request gets an answer.
	go func() { _, _, _ = link.Send(ctx, network.ModelName, strings.NewReader(agyRequest)) }()

	<-values.started

	return stop, done
}

// A server that loses its lock gives up the save of a renewal and waits for its end,
// because another server may already have the database. So does one that's about to stop.
func TestLossDuringSave(t *testing.T) {
	t.Parallel()

	for name, stops := range map[string]bool{"serving": false, "stopping": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var lock losableLock

			fake := secretstoretest.NewFake(0)
			values := cancelledStore{fake, make(chan struct{}), new(atomic.Bool)}

			stop, done := saveRenewal(t, &lock, fake, values)
			defer stop()

			if stops {
				stop()
			}

			select {
			case err := <-done:
				t.Fatalf("the server stopped during the save: %v", err)
			case <-time.After(saveMargin):
			}

			lock.lost.Store(true)

			err := <-done
			if !errors.Is(err, ownership.ErrServerLockLost) || !values.gaveUp.Load() {
				t.Errorf("runLocked() = %v, gave up the save: %t", err, values.gaveUp.Load())
			}
		})
	}
}
