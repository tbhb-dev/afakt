// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/agylogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/codexlogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverprocess"
	"go.tbhb.dev/afakt/internal/adapter/outbound/stackdump"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/adapter/outbound/watchdogrecord"
	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/app/watchdog"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/driver/service"
	"go.tbhb.dev/afakt/internal/support/idbytes"
	"go.tbhb.dev/afakt/internal/support/testkit"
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
	expect := func(method, path, match string) string {
		status := http.StatusOK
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

	expect(http.MethodGet, list, "")
	tag := expect(http.MethodGet, one, "")
	tag = expect(http.MethodPatch, one, tag)
	tag = expect(http.MethodPost, one+"/cordon", tag)
	tag = expect(http.MethodPost, one+"/uncordon", tag)
	expect(http.MethodDelete, one, tag)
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

const (
	createRoute  = "POST /api/v1/secrets"
	dryRunRoute  = createRoute + "?dryRun=true"
	newSignIn    = `{"name":"claude","type":"claude-code-oauth-token"`
	private      = 0o700
	signInFolder = "sign-ins"    // Beside the database.
	tcpAddress   = "tcp-address" // A file.
)

func signIn() string {
	return newSignIn + `,"data":{"token":"` + routeValue + `"}}`
}

// fakeClaude keeps the value that it gets, and hands the home of a check to the test.
type fakeClaude func(home string)

func (fakeClaude) Complete(data secret.Data) (secret.Result, error) {
	var result secret.Result

	result.Data = data

	return result, nil
}

func (f fakeClaude) Check(
	_ context.Context, home string, _ secret.Data,
) (secret.Account, error) {
	f(home)

	return secret.Account{Name: "", Expires: time.Time{}}, nil
}

func (f fakeClaude) Prepare(_ context.Context, home string) (string, error) {
	f(home)

	return "/claude", nil
}

// slowStore saves its one value once the test closes end, so the test decides what happens
// during the save.
type slowStore struct {
	*secretstoretest.Fake

	started, end chan struct{}
}

func newSlowStore(values *secretstoretest.Fake) slowStore {
	return slowStore{values, make(chan struct{}), make(chan struct{})}
}

func (s slowStore) Put(
	ctx context.Context, key string, value []byte,
) (<-chan struct{}, error) {
	close(s.started)

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.end:
	case <-time.After(30 * time.Second): // Only a test that fails waits for this.
	}

	return s.Fake.Put(ctx, key, value)
}

// endSave expects the server to still run after enough, ends the save, and returns what the
// server stopped with. A server that doesn't wait for the save has stopped before.
func (s slowStore) endSave(t *testing.T, enough <-chan time.Time, stopped <-chan error) error {
	t.Helper()

	<-enough

	select {
	case err := <-stopped:
		t.Error("the server stopped during the save")
		close(s.end)

		return err
	default:
		close(s.end)

		return <-stopped
	}
}

// stateFolder returns a folder for a server, by a path without links. A server makes its
// folder private when it takes the lock, and a test that opens the database first
// needs it to be there.
func stateFolder(t *testing.T) string {
	t.Helper()

	folder, err := filepath.EvalSymlinks(socketFolder(t)) // On a Mac, /tmp is a link.
	requireOK(t, err)

	state := filepath.Join(folder, "state")
	requireOK(t, os.Mkdir(state, 0o700))

	return state
}

// noProvider is for a server that gets no model requests.
func noProvider() llmupstream.Options {
	var none llmupstream.Options

	return none
}

// startSignIns runs a whole server whose database is in state. It returns
// what sends a request, and what stops the server. It leaves the
// server's TCP address in state. Each edit changes the server's settings.
func startSignIns(
	t *testing.T, logs *bytes.Buffer, state string, values secrets.ValueStore, claude fakeClaude,
	upstream llmupstream.Options, edits ...func(*config.Config),
) (func(target, body string) (int, string), func() error) {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store, cfg.Folders.Cache = state, state

	if upstream.Dial != nil {
		cfg.Folders.Link = filepath.Join(state, "link.sock")
	}

	for _, edit := range edits {
		edit(&cfg)
	}

	addresses, done := make(chan string, 2), make(chan error, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(logs, nil), addresses})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	providers := secretProviders("")
	providers[secret.ClaudeCodeOAuthToken] = claude

	var noImages secrets.Pull

	go func() { done <- run(ctx, log, cfg, values, providers, upstream, noImages) }()

	for range 2 {
		select {
		case address := <-addresses:
			if address == cfg.Server.Socket {
				continue
			}

			// On another address, other computers could reach it.
			if !strings.HasPrefix(address, cfg.Server.API+":") {
				t.Errorf("the API listens on %s, want %s", address, cfg.Server.API)
			}

			requireOK(t, os.WriteFile(filepath.Join(state, tcpAddress), []byte(address), 0o600))
		case err := <-done:
			t.Fatal(err)
		}
	}

	return caller(t, unixNetwork, cfg.Server.Socket), func() error {
		cancel()

		return <-done
	}
}

// checkKept returns the stored keys after checking the count and the sign-in folder.
func checkKept(t *testing.T, state string, values secrets.ValueStore, count int) []string {
	t.Helper()

	keys, listErr := values.List(t.Context(), "")
	homes, readErr := os.ReadDir(filepath.Join(state, signInFolder))

	err := errors.Join(listErr, readErr)
	if err != nil || len(keys) != count || len(homes) != 0 {
		t.Fatalf("values %v, homes %v: %v", keys, homes, err)
	}

	return keys
}

// checkNoValue expects the made-up value in none of the texts, and in no file in state.
func checkNoValue(t *testing.T, state string, texts ...string) {
	t.Helper()

	requireOK(t, filepath.WalkDir(state, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		content, err := os.ReadFile(path) // #nosec G304 G122 -- The test's own folder.
		texts = append(texts, string(content))

		return err
	}))

	for _, value := range []string{routeValue, base64.StdEncoding.EncodeToString([]byte(routeValue))} {
		if strings.Contains(strings.Join(texts, "\n"), value) {
			t.Errorf("%q left the server: %q", value, texts)
		}
	}
}

// leaveValue leaves what a server leaves that's killed between the audit entry of a new
// secret and its record: the entry and the value.
func leaveValue(t *testing.T, state string, values secrets.ValueStore) {
	t.Helper()

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
	requireOK(t, err)

	var entry secret.AuditEntry

	entry.Event, entry.SecretID = secret.Created, secret.NewID(time.Now(), idbytes.New())
	entry.Version, entry.Actor = 1, "uid:1000"
	requireOK(t, store.AppendSecretAudit(t.Context(), entry))

	_, err = values.Put(t.Context(), secret.Key(deploymentOf(t, store), entry.SecretID, 1),
		[]byte("made-up-7c31"))
	requireOK(t, errors.Join(err, store.Close()))
}

// checkRestart starts a server on what an earlier one left in state and values, and
// expects one whole sign-in there, and nothing of a crash. It returns the answers.
func checkRestart(
	t *testing.T, logs *bytes.Buffer, state string, values secrets.ValueStore,
) string {
	t.Helper()

	// A killed server leaves the home of a check behind.
	requireOK(t, os.MkdirAll(filepath.Join(state, signInFolder, "home-killed", "work"), private))
	leaveValue(t, state, values)

	send, stop := startSignIns(t, logs, state, values, nil, noProvider())
	checkKept(t, state, values, 1)
	askForDump(t)

	_, list := send("GET /api/v1/secrets", "")
	for _, want := range []string{`"name":"claude"`, `"state":"ready"`, `"createdAt":"2`} {
		if strings.Count(list, want) != 1 {
			t.Errorf("after the restart: %s, want %s once", list, want)
		}
	}

	status, taken := send(dryRunRoute, newSignIn+"}")
	if status != http.StatusConflict {
		t.Errorf("dry run with the same name: %d %s", status, taken)
	}

	_, pulled := send("POST /api/v1/image-pulls", `{"reference":"latest"}`)
	if !strings.Contains(pulled, "image-token-missing") {
		t.Errorf("a pull without a token for images: %s", pulled)
	}

	requireOK(t, stop())

	return list + taken
}

// checkOnce does one check of the watchdog. The server names its process, or its port is
// closed if that's 0.
func checkOnce(t *testing.T, server serverprocess.Server, folder string, wantPID int) {
	t.Helper()

	pid, closed := server.Ask(t.Context())
	if pid != wantPID || closed != (wantPID == 0) {
		t.Errorf("process %d, closed %t, want process %d", pid, closed, wantPID)
	}

	requireOK(t, watchdog.Check{
		Name: "server", Server: server, Service: service.Unsupported{},
		Record: watchdogrecord.New(folder), Dumps: stackdump.Folder(folder),
		Log: slog.New(slog.DiscardHandler),
	}.Run(t.Context()))
}

// A server that ends in order saves what it has, and the watchdog lets it.
func TestStopWaitsForSave(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	values, state := secretstoretest.NewFake(0), stateFolder(t)
	slow := newSlowStore(values)
	send, stop := startSignIns(t, &logs, state, slow, func(string) {}, noProvider())

	address, err := os.ReadFile(filepath.Clean(filepath.Join(state, tcpAddress)))
	requireOK(t, err)

	folder, server := t.TempDir(), serverprocess.New(netip.MustParseAddrPort(string(address)))

	created, answer := make(chan int, 1), ""

	go func() {
		status, body := send(createRoute, signIn())
		answer = body

		created <- status
	}()

	<-slow.started

	checkOnce(t, server, folder, os.Getpid())

	stopped := make(chan error, 1)

	go func() { stopped <- stop() }()

	// The save has to last longer than a server that doesn't wait for it takes to stop: 5
	// seconds for the open request, which only the real clock ends, and a moment for the rest.
	enough := time.After(6 * time.Second)

	<-time.After(time.Second) // The port closes at once, and the save goes on.

	for range 4 { // Three misses are a hang, and then the restart fails.
		checkOnce(t, server, folder, 0)
	}

	record, err := os.ReadFile(filepath.Clean(filepath.Join(folder, "watchdog.json")))
	if err != nil || !strings.HasPrefix(string(record), `{"state":"down",`) {
		t.Errorf("the watchdog's record: %s, %v", record, err)
	}

	err = slow.endSave(t, enough, stopped)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stop: %v, want the end of the time for requests", err)
	}

	if status := <-created; status != http.StatusCreated {
		t.Errorf("create: %d", status)
	}

	answer += checkRestart(t, &logs, state, values)
	checkNoValue(t, state, logs.String(), answer)
}

// Each type of secret that the server creates has its own provider.
func TestSecretProviders(t *testing.T) {
	t.Parallel()

	got := make(map[secret.Type]string)
	for kind, provider := range secretProviders("") {
		got[kind] = fmt.Sprintf("%T", provider)
	}

	want := make(map[secret.Type]string)
	want[secret.AgyLogin] = "*agylogin.Provider"
	want[secret.ClaudeCodeOAuthToken] = "*claudecode.Provider"
	want[secret.CodexLogin] = "*codexlogin.Provider"
	want[secret.GitHubPackagesToken] = "*githubpackages.Provider"

	if !maps.Equal(got, want) {
		t.Errorf("providers %v, want %v", got, want)
	}
}

// checkSecondServer expects no server with the settings of cfg beside the one that runs on
// its folder, and no change of the files there.
func checkSecondServer(t *testing.T, cfg config.Config, values secrets.ValueStore) {
	t.Helper()

	var (
		refused  bytes.Buffer
		noImages secrets.Pull
	)

	state := cfg.Folders.Store
	log := slog.New(slog.NewTextHandler(&refused, nil))
	before, _ := filepath.Glob(filepath.Join(state, "*"))
	err := run(t.Context(), log, cfg, values, nil, provider(), noImages)

	want := "uses the folder " + state + ": a second server needs its own AFAKT_STORAGE_ASSETS"
	if !errors.Is(err, ownership.ErrServerRunning) || !strings.Contains(fmt.Sprint(err), want) ||
		refused.Len() != 0 {
		t.Errorf("the second server: %v, log %s", err, &refused)
	}

	// With the built-in database, too.
	builtIn := cfg
	builtIn.PostgresURL = ""

	err = tryStart(t, builtIn)
	if !errors.Is(err, ownership.ErrServerRunning) {
		t.Errorf("with the built-in database: %v", err)
	}

	// An empty file for a stack dump is among them, and a server that starts deletes those.
	after, _ := filepath.Glob(filepath.Join(state, "*"))
	if !slices.Equal(before, after) {
		t.Errorf("the second server made %v of %v", after, before)
	}
}

// While a server checks a token in a home beside its database, a second one on the same
// folder refuses to start, whatever its database and socket are, and leaves the first
// one's files alone.
func TestServersShareFolder(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	values, state := secretstoretest.NewFake(0), stateFolder(t)
	homes, goOn := make(chan string), make(chan struct{})
	send, stop := startSignIns(t, &logs, state, values, func(home string) {
		homes <- home

		<-goOn
	}, provider())

	created := make(chan int, 1)

	go func() {
		status, _ := send(createRoute, signIn())
		created <- status
	}()

	home := <-homes
	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store, cfg.Folders.Link = state, filepath.Join(state, "link.sock")
	cfg.PostgresURL = nothingListens

	checkSecondServer(t, cfg, values)

	_, err := os.Stat(home)
	if err != nil || filepath.Dir(home) != filepath.Join(state, signInFolder) {
		t.Errorf("home %q of the check: %v", home, err)
	}

	// There's no such profile, and only the first server can say so.
	supervisor(t, cfg.Folders.Link)(http.StatusForbidden, `{"type":"error"`)
	close(goOn)

	if status := <-created; status != http.StatusCreated {
		t.Errorf("create: %d", status)
	}

	requireOK(t, stop())

	lock, err := folderLock(t.Context(), cfg)
	requireOK(t, err)

	if lock != nil {
		requireOK(t, lock.Release())
	}
}

// A hosted server has PostgreSQL and no data folder. Start it before the
// servers that use the same database through PgBouncer.
func checkHostedServer(t *testing.T, direct string) {
	t.Helper()

	ctx := restartContext(t)
	cfg := listenerConfig("127.0.0.1", "")
	cfg.PostgresURL = direct

	var entry secret.AuditEntry

	entry.Event, entry.SecretID = secret.Created, secret.NewID(time.Now(), idbytes.New())
	entry.Version, entry.Actor = 1, "tester"

	for start := range 2 {
		var folder string

		withServer(ctx, t, cfg, func(conn client.Client) {
			folder = temporaryNATS(t)
			store, err := postgres.Open(ctx, direct)
			requireOK(t, err)

			if start == 0 {
				requireOK(t, errors.Join(store.AppendSecretAudit(ctx, entry), store.Close()))
				startWaiting(ctx, t, conn)

				return
			}

			found, err := store.HasSecretCreation(ctx, entry.SecretID)
			requireOK(t, errors.Join(err, store.Close()))

			if !found {
				t.Error("audit entry missing after restart")
			}

			// The adapter distinguishes a missing workflow from an unavailable server.
			read, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()

			_, err = (temporalserver.AgentStarter{Client: conn}).Result(read, waitingLaunch)
			if !errors.Is(err, agent.ErrLaunchNotFound) {
				t.Errorf("workflow after restart: %v, want not found", err)
			}
		})

		_, err := os.Stat(folder)
		if !os.IsNotExist(err) {
			t.Errorf("NATS left %s after stop: %v", folder, err)
		}
	}
}

func temporaryNATS(t *testing.T) string {
	t.Helper()

	folders, err := filepath.Glob(filepath.Join(os.TempDir(), "afakt-nats-*"))
	if err != nil || len(folders) != 1 {
		t.Fatalf("temporary NATS folders: %v, %v", folders, err)

		return ""
	}

	return folders[0]
}

// A server with a key file keeps a sign-in in its database, and after a restart gives
// the gateway the same value. It uses the system's store on no system, and on Linux
// that one has nothing to give.
func TestSecretInDatabaseAfterRestart(t *testing.T) {
	t.Parallel()

	checkSecretAfterRestart(t, func(*config.Config) {})
}

// createWithProfile creates the secret of body and the profile try of it, and returns
// the server's answers.
func createWithProfile(
	t *testing.T, send func(target, body string) (int, string), body, provider string,
) string {
	t.Helper()

	status, created := send(createRoute, body)

	var record struct {
		ID string `json:"id"`
	}

	requireOK(t, json.Unmarshal([]byte(created), &record))

	profiled, profile := send("POST /api/v1/llm-profiles",
		fmt.Sprintf(`{"provider":%q,"name":"try","secretID":%q}`, provider, record.ID))
	if status != http.StatusCreated || profiled != http.StatusCreated {
		t.Fatalf("secret %d %s, profile %d %s", status, created, profiled, profile)
	}

	return created + profile
}

func checkSecretAfterRestart(t *testing.T, database func(*config.Config)) {
	t.Helper()

	var logs bytes.Buffer

	state, encoded := stateFolder(t), base64.StdEncoding.EncodeToString(serverKey())
	path := keyFile(t, encoded+"\n", 0o440)
	withKey := func(cfg *config.Config) {
		database(cfg)
		cfg.SecretKeyFile = path
	}

	next, upstream := standIn(t)
	send, stop := startSignIns(t, &logs, state, secretstore.New(), func(string) {},
		upstream, withKey)

	answers := createWithProfile(t, send, signIn(), "claude-code")

	requireOK(t, stop())

	_, stop = startSignIns(t, &logs, state, secretstore.New(), nil, upstream, withKey)

	// The provider checks that it gets the value.
	finish(t, next, supervisor(t, filepath.Join(state, "link.sock"))(http.StatusOK, "one "))
	requireOK(t, stop())

	all := logs.String() + answers
	checkNoValue(t, state, all) // The database file is in state.

	if strings.Contains(all, encoded) || strings.Contains(all, string(serverKey())) {
		t.Errorf("the key left its file: %s", all)
	}
}

// A renewal saves a second version in the database, and after a restart the gateway
// uses that one.
func TestRenewedSignInAfterRestart(t *testing.T) {
	t.Parallel()

	checkRenewalAfterRestart(t, func(*config.Config) {})
}

func checkRenewalAfterRestart(t *testing.T, database func(*config.Config)) {
	t.Helper()

	const renewed = "made-up-access-v2"

	var logs bytes.Buffer

	state := stateFolder(t)
	path := keyFile(t, base64.StdEncoding.EncodeToString(serverKey()), 0o600)
	withKey := func(cfg *config.Config) {
		database(cfg)
		cfg.SecretKeyFile = path
	}
	upstream := agyWants(t, renewed)

	released := make(chan struct{})
	close(released)

	refresher := &fakeAgyRefresher{
		next:  unifiedAgyJSON(renewed, "made-up-refresh-v2", time.Now().Add(time.Hour)),
		calls: atomic.Int64{}, started: make(chan struct{}), once: sync.Once{}, release: released,
	}
	send, stop := startAgyServer(t, &logs, state, secretstore.New(), renewingAgy{refresher},
		upstream, withKey)

	old := unifiedAgyJSON("made-up-access-v1", "made-up-refresh-v1", time.Now().Add(2*time.Minute))
	createWithProfile(t, send, fmt.Sprintf(`{"name":"agy","type":"agy-login","skipCheck":true,`+
		`"data":{"signIn":%q}}`, old), "agy")

	link := filepath.Join(state, "link.sock")

	for start := range 2 {
		if start > 0 {
			_, stop = startAgyServer(t, &logs, state, secretstore.New(), renewingAgy{refresher},
				upstream, withKey)
		}

		answer := agyProxy(t, link)(network.ModelName, agyRequest)
		if answer.status != http.StatusOK || answer.body != "ok" {
			t.Errorf("start %d: %d %q, log %s", start, answer.status, answer.body, &logs)
		}

		requireOK(t, stop())
	}

	if calls := refresher.calls.Load(); calls != 1 || strings.Contains(logs.String(), renewed) {
		t.Errorf("renewals: %d, want 1, and no token in the log %s", calls, &logs)
	}
}

// A server doesn't start with a key file that it can't use. It names the path and what's
// wrong there, and nothing of the content.
func TestSecretKeyFileRefused(t *testing.T) {
	t.Parallel()

	const wrongLength, notBase64 = "32 bytes", "isn't base64"

	const openToOthers = "outside its owner and group"

	key := serverKey()
	encoded := base64.StdEncoding.EncodeToString(key)
	short := base64.StdEncoding.EncodeToString(key[1:])
	long := base64.StdEncoding.EncodeToString(append([]byte("x"), key...))

	for name, test := range map[string]struct{ path, want string }{
		"missing":         {filepath.Join(t.TempDir(), "none"), "no such file"},
		"a folder":        {t.TempDir(), "it's a folder"},
		"empty":           {keyFile(t, "", 0o600), wrongLength},
		"31 bytes":        {keyFile(t, short, 0o600), wrongLength},
		"33 bytes":        {keyFile(t, long, 0o600), wrongLength},
		"a long file":     {keyFile(t, strings.Repeat(encoded, 100), 0o600), wrongLength},
		"not base64":      {keyFile(t, "?"+encoded[1:], 0o600), notBase64},
		"two line breaks": {keyFile(t, encoded+"\n\n", 0o600), notBase64},
		"a split line":    {keyFile(t, encoded[:8]+"\n"+encoded[8:], 0o600), notBase64},
		"others read":     {keyFile(t, encoded, 0o604), openToOthers},
		"others write":    {keyFile(t, encoded, 0o602), openToOthers},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cfg := listenerConfig("127.0.0.1", "")
			cfg.Folders.Store, cfg.SecretKeyFile = stateFolder(t), test.path

			err := tryStart(t, cfg)
			message := fmt.Sprint(err)

			if err == nil || !strings.Contains(message, "AFAKT_SECRET_KEY_FILE: "+test.path+": ") ||
				!strings.Contains(message, test.want) || strings.Contains(message, encoded[8:20]) {
				t.Errorf("Run() = %v, want %s and %q", err, test.path, test.want)
			}

			_, err = os.Stat(filepath.Join(cfg.Folders.Store, "server.db"))
			if !os.IsNotExist(err) {
				t.Errorf("the server opened its database: %v", err)
			}
		})
	}
}

// CI runs this beside the store contracts. Each server has a schema, and so a database
// and a lock of its own.
func TestSecretsWithPostgres(t *testing.T) {
	t.Parallel()

	direct := os.Getenv("AFAKT_TEST_SERVER_POSTGRES")
	if direct == "" {
		t.Skip("set AFAKT_TEST_SERVER_POSTGRES")
	}

	// emptied runs reset, which empties the schema name, and returns what makes it the
	// database of a server.
	emptied := func(t *testing.T, name, reset string) func(*config.Config) {
		t.Helper()

		_, err := storetest.OpenSQL(t, "pgx", direct).ExecContext(t.Context(), reset)
		requireOK(t, err)

		return func(cfg *config.Config) { cfg.PostgresURL = direct + " search_path=" + name }
	}

	t.Run("after a restart", func(t *testing.T) {
		t.Parallel()

		const reset = "DROP SCHEMA IF EXISTS key_file CASCADE; CREATE SCHEMA key_file"

		checkSecretAfterRestart(t, emptied(t, "key_file", reset))
	})

	t.Run("after a renewal and a restart", func(t *testing.T) {
		t.Parallel()

		const reset = "DROP SCHEMA IF EXISTS renewal CASCADE; CREATE SCHEMA renewal"

		checkRenewalAfterRestart(t, emptied(t, "renewal", reset))
	})

	t.Run("without a key file", func(t *testing.T) {
		t.Parallel()

		const reset = "DROP SCHEMA IF EXISTS no_key_file CASCADE; CREATE SCHEMA no_key_file"

		var logs bytes.Buffer

		send, stop := startSignIns(t, &logs, stateFolder(t), secretstore.New(),
			func(string) {}, noProvider(), emptied(t, "no_key_file", reset))

		status, refused := send(createRoute, signIn())
		if status != http.StatusServiceUnavailable ||
			!strings.Contains(refused, "AFAKT_SECRET_KEY_FILE") {
			t.Errorf("create: %d %s", status, refused)
		}

		requireOK(t, stop())
	})
}

// Text that JSON escapes, and text outside ASCII, as it stands in a sign-in file.
const awkward = `\"\\\né<&> é ß ∑ 🙂 ` + " "

// fullFile is head and tail with as many escaped characters between them as make 32 KiB,
// and a line break at the end.
func fullFile(head, tail string) string {
	const limit, pair = 32 << 10, `\"`

	start, end := head+`"pad":"`+awkward, `",`+tail+"\n"
	left := limit - len(start) - len(end)

	return start + strings.Repeat(pair, left/len(pair)) + strings.Repeat("x", left%len(pair)) + end
}

func codexFile(exp time.Time, refresh string) (string, string) {
	claims := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, exp.Unix()))
	head := `{"auth_mode":"chatgpt",`
	tail := `"tokens":{"access_token":"e30.` + claims + `.made-up","account_id":"a",` +
		`"refresh_token":"` + refresh + `","id_token":"made-up-i"}}`

	return head, tail
}

func agyFile(exp time.Time, access string) (string, string) {
	return `{`, fmt.Sprintf(`"token":{"access_token":%q,"refresh_token":"made-up-r",`+
		`"expiry":%q},"unified":true}`, access, exp.UTC().Format(time.RFC3339))
}

// signInCase is one vendor's sign-in from the person to the renewed item.
type signInCase struct {
	kind                  secret.Type
	given, kept, renewed  string
	version, input, after string // What the stand-in prints, reads, and writes.
}

func signInCases() []signInCase {
	old, later := time.Now().Add(time.Minute), time.Now().Add(time.Hour)
	head, tail := codexFile(old, "made-up-r")
	codex := " " + head + `"note":"` + awkward + `",` + tail + "\r\n"
	agyHead, agyTail := agyFile(old, "made-up-old")
	agy := agyHead + `"note":"` + awkward + `",` + agyTail

	return []signInCase{
		{
			secret.CodexLogin, codex, codex, fullFile(codexFile(later, "made-up-2")),
			"codex-cli 0.180.0", ".codex/auth.json", ".codex/auth.json",
		},
		{
			secret.AgyLogin, " \n" + agy + "\n\n ", agy, fullFile(agyFile(later, "made-up-new")),
			"1.6.4", ".gemini/antigravity-cli/antigravity-oauth-token",
			".gemini/antigravity-cli/antigravity-oauth-token-unified",
		},
	}
}

// The vendor's tool gets exactly the bytes that the person gave, except for the space at
// both ends for agy. After a renewal, the store has exactly the bytes that the tool wrote,
// also for a file of 32 KiB, which is longer than that once it's encoded.
func TestSignInFilesStayByteForByte(t *testing.T) {
	t.Parallel()

	for _, test := range signInCases() {
		t.Run(string(test.kind), func(t *testing.T) {
			t.Parallel()

			checkSignIn(t, test)
		})
	}
}

// addStandIn adds the provider of the case, whose tool keeps what it gets in the file seen,
// and then writes the file renewed in its place.
func addStandIn(
	t *testing.T, providers map[secret.Type]secrets.Provider, test signInCase,
	seen, renewed string,
) {
	t.Helper()

	dir := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = --version ] && { echo '%s'; exit 0; }\n"+
		"cp \"$HOME/%s\" '%s' && cp '%s' \"$HOME/%s\"\n",
		test.version, test.input, seen, renewed, test.after)

	if test.kind == secret.CodexLogin {
		testkit.WriteProgram(t, filepath.Join(dir, "codex"), []byte(script))

		vendor := codexlogin.Codex("")
		vendor.Folders = []string{dir}
		providers[test.kind] = codexlogin.New(vendor)

		return
	}

	testkit.WriteProgram(t, filepath.Join(dir, "agy"), []byte(script))

	vendor := agylogin.Agy("")
	vendor.Folders = []string{dir}
	providers[test.kind] = agylogin.New(vendor)
}

func checkSignIn(t *testing.T, test signInCase) {
	t.Helper()

	ctx, out, state := t.Context(), t.TempDir(), stateFolder(t)
	seen, renewed := filepath.Join(out, "seen"), filepath.Join(out, "renewed")
	requireOK(t, os.WriteFile(renewed, []byte(test.renewed), 0o600))

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(ctx)
	requireOK(t, err)

	defer func() { requireOK(t, store.Close()) }()

	values, log := secretstoretest.NewFake(0), slog.New(slog.DiscardHandler)
	service := secrets.New(store, values, store, &fakeLock{nil}, log, deploymentOf(t, store))
	homes, err := vendortool.PrepareSignIns(ctx, log, state)
	requireOK(t, err)

	providers := make(map[secret.Type]secrets.Provider)
	addStandIn(t, providers, test, seen, renewed)

	creator := secrets.NewCreator(service, providers, homes, nil)

	var request secrets.NewSecret

	request.Record.ProjectID, request.Record.Name = defaultProject, "sign-in"
	request.Record.Type, request.Actor = test.kind, "person"
	request.Data = secret.TextData(test.kind.Field(), test.given)
	request.SkipCheck = test.kind == secret.AgyLogin // Nothing can check agy's.

	record, err := creator.Create(ctx, request)
	requireOK(t, err)

	first, err := service.GrantForProfile(ctx, record.ID)
	requireOK(t, err)
	requireOK(t, creator.Refresh(ctx, record.ID, 1))

	second, err := service.GrantForProfile(ctx, record.ID)
	requireOK(t, err)

	got, err := fs.ReadFile(os.DirFS(out), "seen")
	requireOK(t, err)

	if string(first.Value()) != test.kept || string(got) != test.kept {
		t.Errorf("the person's file changed: grant %q, tool %q", first.Value(), got)
	}

	item, err := values.Get(ctx, secret.Key(deploymentOf(t, store), record.ID, 2))
	requireOK(t, err)

	if len(test.renewed) != 32<<10 || len(item) <= 32<<10 {
		t.Fatalf("the case is too small: file %d, item %d", len(test.renewed), len(item))
	}

	if string(second.Value()) != test.renewed || second.Version != 2 {
		t.Errorf("the renewed file changed: %d bytes, version %d",
			len(second.Value()), second.Version)
	}
}
