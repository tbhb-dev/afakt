// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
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

	return lock, err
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

	return Run("")(ctx, slog.New(slog.DiscardHandler), cfg)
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
		checkReport(t, cfg.Folders.Link, reportBody, 503, "workers-unavailable")

		database, err := sql.Open("pgx", cfg.PostgresURL)
		requireOK(t, err)
		requireOK(t, database.QueryRowContext(t.Context(), noWorkers).Scan(new(int)))
		requireOK(t, database.Close())

		return
	}

	err = tryStart(t, other)
	if !errors.Is(err, ownership.ErrServerRunning) {
		t.Errorf("same database: %v, want ErrServerRunning", err)
	}
}

// checkDirectPooler expects no start with the pooler's address as the direct one, which
// the operator named. It has to be direct.
func checkDirectPooler(t *testing.T, cfg config.Config) {
	t.Helper()

	cfg.PostgresDirectURL = cfg.PostgresURL

	err := tryStart(t, cfg)
	if !errors.Is(err, ownership.ErrPooled) {
		t.Fatalf("a pooler as the direct address: %v", err)
	}
}

// CI runs this beside the store contracts. The server takes the database it's
// given, so it can't share theirs.
func TestPooledStart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	direct, pooler := os.Getenv("AFAKT_TEST_SERVER_POSTGRES"), os.Getenv("AFAKT_TEST_PGBOUNCER")
	if direct == "" {
		t.Skip("set AFAKT_TEST_SERVER_POSTGRES")
	}

	t.Run("hosted", func(t *testing.T) { checkHostedServer(t, direct) })

	if pooler == "" {
		t.Skip("set AFAKT_TEST_PGBOUNCER")
	}

	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "api.sock"))
	cfg.Folders.Link = filepath.Join(socketFolder(t), "link.sock")
	cfg.Folders.Store = t.TempDir()
	cfg.PostgresURL = direct + " " + pooler // The pooler's keys win.

	checkDirectPooler(t, cfg)

	// The server without the lock goes first, because the other one saves a worker's report.
	for position, directURL := range []string{"", direct} {
		cfg.PostgresDirectURL = directURL
		ctx, stop := context.WithCancel(t.Context())
		reader, writer := io.Pipe()
		done := make(chan error, 1)

		go func() {
			done <- Run("")(ctx, slog.New(slog.NewTextHandler(writer, nil)), cfg)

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

		// Both servers listen, but only the one with the lock can use secrets.
		links, _ := filepath.Glob(cfg.Folders.Link)
		got := [2]int{strings.Count(logged.String(), "AFAKT_POSTGRES_DIRECT_URL"), len(links)}

		if got != [2]int{1 - position, 1} { // Only the first one warns.
			t.Errorf("direct %q: %d warnings and sockets, log %s", directURL, got, &logged)
		}

		if directURL == "" {
			checkNoGateway(t, cfg.Folders.Link)
		} else {
			checkReport(t, cfg.Folders.Link, reportBody, 200, "{}")
		}

		checkWorkerRoutes(t, cfg.Server.Socket, directURL != "")
		checkRefused(t, cfg)
		stop()
		requireOK(t, <-done)
	}
}

// checkWorkerRoutes asks each route of workers about studio, which has reported to a
// server with the lock. A server without it refuses them all.
func checkWorkerRoutes(t *testing.T, socket string, sole bool) {
	t.Helper()

	const list, one = "/api/v1/workers", "/api/v1/workers/studio"

	api := clientTransport(t, unixNetwork, socket)
	expect := func(method, path, match string, status int) string {
		if !sole {
			status = http.StatusServiceUnavailable
		}

		body := ""
		if method == http.MethodPatch {
			body = `[{"op":"add","path":"/labels/network","value":"home"}]`
		}

		tag, got := workerExchange(t.Context(), t, api, method, path, match, body)
		if got != status {
			t.Errorf("%s %s with the lock %t: %d, want %d", method, path, sole, got, status)
		}

		return tag
	}

	expect(http.MethodGet, list, "", http.StatusOK)
	tag := expect(http.MethodGet, one, "", http.StatusOK)
	tag = expect(http.MethodPatch, one, tag, http.StatusOK)
	tag = expect(http.MethodPost, one+"/cordon", tag, http.StatusOK)
	tag = expect(http.MethodPost, one+"/uncordon", tag, http.StatusOK)
	expect(http.MethodDelete, one, tag, http.StatusNoContent)
}

// workerExchange sends one request to the API, and returns the ETag and the status.
func workerExchange(
	ctx context.Context, t *testing.T, api http.RoundTripper, method, path, match, body string,
) (string, int) {
	t.Helper()

	request, err := http.NewRequestWithContext(ctx, method, "http://localhost"+path,
		strings.NewReader(body))
	if err != nil || request == nil {
		t.Fatal(err)

		return "", 0 // for nilaway, which doesn't see that Fatal ends the test
	}

	if match != "" {
		request.Header.Set("If-Match", match)
	}

	response, err := api.RoundTrip(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return "", 0
	}

	requireOK(t, response.Body.Close())

	return response.Header.Get("ETag"), response.StatusCode
}

func deploymentOf(t *testing.T, store sqlite.Store) string {
	t.Helper()

	deployment, err := store.DeploymentID(t.Context())
	requireOK(t, err)

	return deployment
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

	providers := secretProviders("")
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

	var noImages secrets.Pull

	go func() {
		done <- runLocked(ctx, log, cfg, hold, open, values, providers, provider(), noImages)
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

// A server with PostgreSQL and no data folder goes on to the database.
func TestPostgresWithoutFolder(t *testing.T) {
	t.Parallel()

	cfg := listenerConfig("127.0.0.1", "")
	cfg.PostgresURL = nothingListens

	err := tryStart(t, cfg)
	if err == nil || !strings.Contains(err.Error(), "AFAKT_POSTGRES_URL") {
		t.Fatalf("without a folder the server didn't reach PostgreSQL: %v", err)
	}
}
