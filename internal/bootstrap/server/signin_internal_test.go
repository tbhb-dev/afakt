// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/driver/service"
)

const (
	createRoute = "POST /api/v1/secrets"
	dryRunRoute = createRoute + "?dry_run=true"
	newSignIn   = `{"name":"claude","type":"claude-code-oauth-token"`
	private     = 0o700
	tcpAddress  = "tcp-address" // A file.
)

func signIn() string {
	return newSignIn + `,"value":"` + base64.StdEncoding.EncodeToString([]byte(routeValue)) + `"}`
}

// fakeClaude keeps the value that it gets, and hands the home of a check to the test.
type fakeClaude func(home string)

func (fakeClaude) Create(
	ctx context.Context, _ string, person port.SecretPerson, _ port.SecretOptions,
) (port.SecretResult, error) {
	var result port.SecretResult

	value, err := person.Ask(ctx, port.SecretQuestion{}) //nolint:exhaustruct_v5 // A fake.
	result.Value = value

	return result, err //nolint:wrapcheck // A fake.
}

func (f fakeClaude) Check(
	_ context.Context, home string, _ port.SecretValue,
) (port.SecretAccount, error) {
	f(home)

	return port.SecretAccount{ClientID: "", Name: ""}, nil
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

func (s slowStore) Put(ctx context.Context, key string, value []byte) error {
	close(s.started)

	select {
	case <-ctx.Done():
		return ctx.Err() //nolint:wrapcheck // A fake.
	case <-s.end:
	case <-time.After(30 * time.Second): // Only a test that fails waits for this.
	}

	return s.Fake.Put(ctx, key, value) //nolint:wrapcheck // A fake.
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

// stateFolder returns a folder for a server, by a path without links.
func stateFolder(t *testing.T) string {
	t.Helper()

	folder, err := filepath.EvalSymlinks(socketFolder(t)) // On a Mac, /tmp is a link.
	requireOK(t, err)

	return filepath.Join(folder, "state")
}

// startSignIns runs a whole server whose database is in state, or in memory. It returns
// what sends a request, and what stops the server. It leaves the
// server's TCP address in state.
func startSignIns(
	t *testing.T, logs *bytes.Buffer, state string, values port.SecretValueStore, claude fakeClaude,
	dial llmupstream.Dial, roots *x509.CertPool,
) (func(target, body string) (int, string), func() error) {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store = state

	if dial != nil {
		cfg.Folders.Link = filepath.Join(state, "link.sock")
	}

	addresses, done := make(chan string, 2), make(chan error, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(logs, nil), addresses})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	//nolint:exhaustive // As in secretProviders.
	claudeOnly := map[secret.Type]port.SecretProvider{secret.ClaudeCodeOAuthToken: claude}

	go func() { done <- run(ctx, log, cfg, values, claudeOnly, dial, roots) }()

	for range 2 {
		select {
		case address := <-addresses:
			if state != "" && address != cfg.Server.Socket {
				requireOK(t, os.WriteFile(filepath.Join(state, tcpAddress), []byte(address), 0o600))
			}
		case err := <-done:
			t.Fatal(err)
		}
	}

	return caller(t, unixNetwork, cfg.Server.Socket), func() error {
		cancel()

		return <-done
	}
}

// checkKept expects this many values, and no home for a tool.
func checkKept(t *testing.T, state string, values port.SecretValueStore, count int) {
	t.Helper()

	keys, listErr := values.List(t.Context(), "")
	homes, readErr := os.ReadDir(filepath.Join(state, signInFolder))

	err := errors.Join(listErr, readErr)
	if err != nil || len(keys) != count || len(homes) != 0 {
		t.Errorf("values %v, homes %v: %v", keys, homes, err)
	}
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

		return err //nolint:wrapcheck // Has the path.
	}))

	for _, value := range []string{routeValue, base64.StdEncoding.EncodeToString([]byte(routeValue))} {
		if strings.Contains(strings.Join(texts, "\n"), value) {
			t.Errorf("%q left the server: %q", value, texts)
		}
	}
}

// checkRestart starts a server on what an earlier one left in state and values, and
// expects one whole sign-in there. It returns the answers.
func checkRestart(
	t *testing.T, logs *bytes.Buffer, state string, values port.SecretValueStore,
) string {
	t.Helper()

	// A killed server leaves the home of a check behind.
	requireOK(t, os.MkdirAll(filepath.Join(state, signInFolder, "home-killed", "work"), private))

	send, stop := startSignIns(t, logs, state, values, nil, nil, nil)
	checkKept(t, state, values, 1)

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

	requireOK(t, stop())

	return list + taken
}

func TestDryRunStoresNothing(t *testing.T) {
	t.Parallel()

	var (
		logs bytes.Buffer
		home string
	)

	values, state := secretstoretest.NewFake(0), stateFolder(t)
	send, stop := startSignIns(t, &logs, state, values, func(dir string) { home = dir }, nil, nil)

	status, answer := send(dryRunRoute, newSignIn+"}")
	if status != http.StatusOK || answer != `{"tool":"/claude"}`+"\n" ||
		filepath.Dir(home) != filepath.Join(state, signInFolder) {
		t.Errorf("dry run: %d %s, home %q", status, answer, home)
	}

	status, refusal := send(dryRunRoute, signIn())
	if status != http.StatusBadRequest {
		t.Errorf("dry run with a value: %d %s", status, refusal)
	}

	checkKept(t, state, values, 0)
	requireOK(t, stop())
	checkNoValue(t, state, logs.String(), answer, refusal)

	store, err := openStore(t.Context(), state)
	requireOK(t, err)

	defer func() { _ = store.Close() }()

	records, listErr := store.ListSecrets(t.Context())
	//nolint:exhaustruct_v5 // All of them.
	entries, auditErr := store.ReadSecretAudit(t.Context(), secret.AuditQuery{})

	err = errors.Join(listErr, auditErr)
	if err != nil || len(records) != 0 || len(entries) != 0 {
		t.Errorf("the database has %v and %v: %v", records, entries, err)
	}
}

// A server that ends in order saves what it has, and the watchdog lets it.
func TestStopWaitsForSave(t *testing.T) {
	var logs bytes.Buffer

	values, state := secretstoretest.NewFake(0), stateFolder(t)
	slow := newSlowStore(values)
	send, stop := startSignIns(t, &logs, state, slow, func(string) {}, nil, nil)

	address, err := os.ReadFile(filepath.Join(state, tcpAddress)) // #nosec G304 -- As above.
	requireOK(t, err)

	args := []string{"--service=server", "--address=" + string(address), "--folder=" + t.TempDir()}

	created := make(chan int, 1)

	go func() {
		status, _ := send(createRoute, signIn())
		created <- status
	}()

	<-slow.started

	requireOK(t, watchdog.Run(t.Context(), args, io.Discard, service.Unsupported{}))

	stopped := make(chan error, 1)

	go func() { stopped <- stop() }()

	// The save has to last longer than a server that doesn't wait for it takes to stop: 5
	// seconds for the open request, which only the real clock ends, and a moment for the rest.
	enough := time.After(6 * time.Second)

	<-time.After(time.Second) // The port closes at once, and the save goes on.

	for range 4 { // Three misses are a hang, and then the restart fails.
		requireOK(t, watchdog.Run(t.Context(), args, io.Discard, service.Unsupported{}))
	}

	// Only now, so that this time passes while the tests run that can't be parallel.
	t.Parallel()

	err = slow.endSave(t, enough, stopped)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stop: %v, want the end of the time for requests", err)
	}

	if status := <-created; status != http.StatusCreated {
		t.Errorf("create: %d", status)
	}

	checkRestart(t, &logs, state, values)
}

func TestSignInSurvivesRestart(t *testing.T) {
	t.Parallel()

	var (
		logs bytes.Buffer
		home string
		mode fs.FileMode
	)

	values, state := secretstoretest.NewFake(0), stateFolder(t)
	send, stop := startSignIns(t, &logs, state, values, func(folder string) {
		info, err := os.Stat(folder)
		if err == nil {
			home, mode = folder, info.Mode()
		}
	}, nil, nil)

	status, answer := send(createRoute, signIn())
	if status != http.StatusCreated || mode != fs.ModeDir|private ||
		filepath.Dir(home) != filepath.Join(state, signInFolder) {
		t.Errorf("create: %d %s, home %q with mode %v", status, answer, home, mode)
	}

	checkKept(t, state, values, 1)
	requireOK(t, stop())

	answer += checkRestart(t, &logs, state, values)
	checkNoValue(t, state, logs.String(), answer)
}

func TestSignInNeedsDisk(t *testing.T) {
	temporary := socketFolder(t)
	t.Setenv("TMPDIR", temporary)

	var logs bytes.Buffer

	send, stop := startSignIns(t, &logs, "", secretstoretest.NewFake(0), nil, nil, nil)

	status, answer := send(createRoute, signIn())
	if status != http.StatusServiceUnavailable ||
		!strings.Contains(answer, "secret-store-unavailable") {
		t.Errorf("create: %d %s", status, answer)
	}

	requireOK(t, stop())

	left, err := os.ReadDir(temporary)
	if err != nil || len(left) != 0 {
		t.Errorf("temporary folder: %v, %v", left, err)
	}
}

// While a server checks a token, one with the other kind of database on the same folder
// refuses to start, whatever its own socket is, and leaves the first one's files alone.
func TestServersShareFolder(t *testing.T) {
	t.Parallel()

	var logs, refused bytes.Buffer

	values, state := secretstoretest.NewFake(0), stateFolder(t)
	homes, goOn := make(chan string), make(chan struct{})
	send, stop := startSignIns(t, &logs, state, values, func(home string) {
		homes <- home

		<-goOn
	}, dialPublic, nil)

	created := make(chan int, 1)

	go func() {
		status, _ := send(createRoute, signIn())
		created <- status
	}()

	home := <-homes

	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store, cfg.Folders.Link = state, filepath.Join(state, "link.sock")
	cfg.PostgresURL = nothingListens

	log, files := slog.New(slog.NewTextHandler(&refused, nil)), filepath.Join(state, "*")
	before, _ := filepath.Glob(files)
	err := run(t.Context(), log, cfg, values, nil, dialPublic, nil)

	want := "uses the folder " + state + ": a second server needs its own AFAKT_STORAGE_ASSETS"
	if !errors.Is(err, port.ErrServerRunning) || !strings.Contains(fmt.Sprint(err), want) ||
		refused.Len() != 0 {
		t.Errorf("the second server: %v, log %s", err, &refused)
	}

	_, err = os.Stat(home)
	requireOK(t, err)

	// An empty file for a stack dump is among them, and a server that starts deletes those.
	after, _ := filepath.Glob(files)
	if !slices.Equal(before, after) {
		t.Errorf("the second server made %v of %v", after, before)
	}

	// There's no such profile, and only the first server can say so.
	supervisor(t, cfg.Folders.Link)(http.StatusForbidden, `{"type":"error"`)
	close(goOn)

	if status := <-created; status != http.StatusCreated {
		t.Errorf("create: %d", status)
	}

	requireOK(t, stop())

	lock, err := lockFolder(t.Context(), log, cfg)
	requireOK(t, err)

	if lock != nil {
		requireOK(t, lock.Release())
	}
}

func TestSignInHomes(t *testing.T) {
	t.Parallel()

	root := stateFolder(t)
	moved := filepath.Join(root, "moved")
	requireOK(t, os.MkdirAll(moved, private))

	open := func(folder string) error {
		return os.Chmod(folder, 0o777) // #nosec G302 -- Another user can write.
	}

	const good, postgres = "good", "postgres"

	for name, prepare := range map[string]func(store string) error{
		good: func(string) error { return nil },
		"link": func(store string) error {
			homes, target := filepath.Join(store, signInFolder), filepath.Join(root, "target")

			return errors.Join(os.Rename(homes, target), os.Symlink(target, homes))
		},
		"open parent": func(store string) error { return open(filepath.Dir(store)) },
		"open parent of a link": func(store string) error {
			return errors.Join(os.Rename(store, moved+"/run"), os.Symlink("../moved/run", store), open(moved))
		},
		postgres: func(string) error { return nil },
	} {
		store := filepath.Join(root, name, "run")
		left := filepath.Join(store, signInFolder, "home-left")
		requireOK(t, os.MkdirAll(left, private))
		requireOK(t, errors.Join(os.WriteFile(store+"/link.sock", nil, 0o600), prepare(store)))

		cfg, want := listenerConfig("", ""), "<nil>"
		cfg.Folders.Store = store

		switch name {
		case good:
			want = "{" + filepath.Dir(left) + "}"
		case postgres:
			cfg.PostgresURL = "postgres://db"
		}

		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))
		got := fmt.Sprint(signInHomes(t.Context(), log, cfg))

		_, err := os.Stat(left)
		_, linkErr := os.Stat(store + "/link.sock")

		deletes := slices.Contains([]string{good, postgres}, name)
		if got != want || errors.Is(err, fs.ErrNotExist) != deletes || linkErr != nil {
			t.Errorf("%s: got %s, want %s, and what's left: %v, %v", name, got, want, err, linkErr)
		}

		text := logs.String()
		named := strings.Contains(text, "hold a token") &&
			strings.Contains(text, filepath.Dir(left))

		if named == deletes || deletes != (text == "") {
			t.Errorf("%s: only a folder that stays is in the log: %s", name, text)
		}
	}
}

func TestTrustedPath(t *testing.T) {
	t.Parallel()

	loop := filepath.Join(filepath.Dir(stateFolder(t)), "loop")
	requireOK(t, os.Symlink(loop, loop))

	_, err := trustedPath(loop)
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("a loop of links: %v", err)
	}

	if replaceable(os.Geteuid(), private) || !replaceable(os.Geteuid()+1, private) {
		t.Error("another user's folder has to be unsafe, and only that one")
	}
}
