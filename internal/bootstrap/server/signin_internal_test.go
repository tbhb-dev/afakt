// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverprocess"
	"go.tbhb.dev/afakt/internal/adapter/outbound/stackdump"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/watchdogrecord"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/app/watchdog"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/driver/service"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

const (
	createRoute  = "POST /api/v1/secrets"
	dryRunRoute  = createRoute + "?dry_run=true"
	newSignIn    = `{"name":"claude","type":"claude-code-oauth-token"`
	private      = 0o700
	signInFolder = "sign-ins"    // Beside the database.
	tcpAddress   = "tcp-address" // A file.
)

func signIn() string {
	return newSignIn + `,"value":"` + base64.StdEncoding.EncodeToString([]byte(routeValue)) + `"}`
}

// fakeClaude keeps the value that it gets, and hands the home of a check to the test.
type fakeClaude func(home string)

func (fakeClaude) Clean(value secret.Bytes) (secret.Result, error) {
	var result secret.Result

	result.Value = value

	return result, nil
}

func (f fakeClaude) Check(
	_ context.Context, home string, _ secret.Bytes,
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
// server's TCP address in state.
func startSignIns(
	t *testing.T, logs *bytes.Buffer, state string, values secrets.ValueStore, claude fakeClaude,
	upstream llmupstream.Options,
) (func(target, body string) (int, string), func() error) {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store, cfg.Folders.Cache = state, state

	if upstream.Dial != nil {
		cfg.Folders.Link = filepath.Join(state, "link.sock")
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
	for _, want := range []string{`"name":"claude"`, `"state":"ready"`, `"created_at":"2`} {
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

	address, err := os.ReadFile(filepath.Join(state, tcpAddress)) // #nosec G304 -- As above.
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

	// #nosec G304 -- As above.
	record, err := os.ReadFile(filepath.Join(folder, "watchdog.json"))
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

	//nolint:exhaustive // The other types have no provider here yet.
	want := map[secret.Type]string{
		secret.AgyLogin:             "*agylogin.Provider",
		secret.ClaudeCodeOAuthToken: "*claudecode.Provider",
		secret.CodexLogin:           "*codexlogin.Provider",
		secret.GitHubPackagesToken:  "*githubpackages.Provider",
	}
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
