// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"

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
	ctx context.Context, _ string, person secrets.Person, _ port.SecretOptions,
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

	return port.SecretAccount{Name: "", Expires: time.Time{}}, nil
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
		return nil, ctx.Err() //nolint:wrapcheck // A fake.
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

// startSignIns runs a whole server whose database is in state, or in memory. It returns
// what sends a request, and what stops the server. It leaves the
// server's TCP address in state.
func startSignIns(
	t *testing.T, logs *bytes.Buffer, state string, values secrets.ValueStore, claude fakeClaude,
	upstream llmupstream.Options,
) (func(target, body string) (int, string), func() error) {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store = state

	if upstream.Dial != nil {
		cfg.Folders.Link = filepath.Join(state, "link.sock")
	}

	addresses, done := make(chan string, 2), make(chan error, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(logs, nil), addresses})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	providers := secretProviders()
	providers[secret.ClaudeCodeOAuthToken] = claude

	go func() { done <- run(ctx, log, cfg, values, providers, upstream, nil) }()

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
	t *testing.T, logs *bytes.Buffer, state string, values secrets.ValueStore,
) string {
	t.Helper()

	// A killed server leaves the home of a check behind.
	requireOK(t, os.MkdirAll(filepath.Join(state, signInFolder, "home-killed", "work"), private))

	send, stop := startSignIns(t, logs, state, values, nil, noProvider())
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
	send, stop := startSignIns(
		t,
		&logs,
		state,
		values,
		func(dir string) { home = dir },
		noProvider(),
	)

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

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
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

	created := make(chan int, 1)

	go func() {
		status, _ := send(createRoute, signIn())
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
	}, noProvider())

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

func TestCodexSignIn(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	values, state := secretstoretest.NewFake(0), stateFolder(t)
	send, stop := startSignIns(t, &logs, state, values, nil, noProvider())
	stop = sync.OnceValue(stop)

	t.Cleanup(func() { requireOK(t, stop()) })

	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	raw, claims := codexAuthJSON(expires.Unix())
	encoded := base64.StdEncoding.EncodeToString([]byte(raw))
	wrong := strings.Replace(raw, "chatgpt", "synthetic-invalid-mode", 1)
	bad := base64.StdEncoding.EncodeToString([]byte(wrong))

	var answers strings.Builder

	expect := func(route, body string, wantStatus int, parts ...string) string {
		t.Helper()

		status, reply := send(route, body)
		answers.WriteString(reply)

		if status != wantStatus {
			t.Fatalf("%s gave HTTP %d, want %d", route, status, wantStatus)
		}

		for _, part := range parts {
			if !strings.Contains(reply, part) {
				t.Fatalf("%s reply is missing %q", route, part)
			}
		}

		return reply
	}

	const prefix = `{"name":"chat","type":"codex-login","value":"`

	expect(createRoute, prefix+bad+`"}`, http.StatusUnprocessableEntity, "auth_mode")
	expect(createRoute, prefix+encoded+`","skip_check":true}`, http.StatusUnprocessableEntity)
	checkKept(t, state, values, 0)

	created := expect(createRoute, prefix+encoded+`"}`, http.StatusCreated,
		`"state":"ready"`, `"expiry":"exact"`, expires.Format(time.RFC3339))

	var record struct {
		ID string `json:"id"`
	}

	requireOK(t, json.Unmarshal([]byte(created), &record))
	checkSavedCodex(t, state, record.ID, raw, values, expect)
	requireOK(t, stop())

	for _, part := range []string{claims, "dGVzdA", "synthetic-", encoded, bad} {
		if strings.Contains(answers.String()+logs.String(), part) {
			t.Fatal("a Codex sign-in value appeared in an answer or a log")
		}
	}
}

func checkSavedCodex(
	t *testing.T, state, secretID, raw string, values secrets.ValueStore,
	expect func(string, string, int, ...string) string,
) {
	t.Helper()

	for _, key := range checkKept(t, state, values, 1) {
		value, err := values.Get(t.Context(), key)
		if err != nil || string(value) != raw {
			t.Fatal("the stored file differs from the upload")
		}
	}

	const (
		profiles = "/api/v1/llm-profiles"
		ref      = profiles + "/codex:trial"
		expire   = "UPDATE secrets SET expires_at='2000-01-01T00:00:00.000000Z' WHERE id=?"
	)

	req := fmt.Sprintf(`{"provider":"codex","name":"trial","secret_id":%q}`, secretID)
	expect("POST "+profiles, req, http.StatusCreated, `"state":"not-loaded"`)
	expect("GET "+ref, "", http.StatusOK, `"state":"ready"`)

	database, err := sql.Open("sqlite", filepath.Join(state, "server.db"))
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, database.Close()) })

	_, err = database.ExecContext(t.Context(), expire, secretID)
	requireOK(t, err)

	expect("GET "+ref, "", http.StatusOK, `"state":"needs-rotation"`)
	expect("GET "+profiles, "", http.StatusOK, `"state":"needs-rotation"`)
}

func codexAuthJSON(seconds int64) (string, string) {
	const (
		fields = `"account_id":"synthetic-account","refresh_token":"synthetic-refresh","id_token":"synthetic-id"`
		header = `"auth_mode":"chatgpt","tokens":{"access_token":"e30.%s.dGVzdA",`
	)

	claims := base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, `{"exp":%d}`, seconds))

	return fmt.Sprintf(" {\n"+header+fields+"}}\n", claims), claims
}

func TestCodexCheckExpiry(t *testing.T) {
	t.Parallel()

	provider := secretProviders()[secret.CodexLogin]

	rapid.Check(t, func(run *rapid.T) {
		seconds := rapid.Int64Range(1, 3600).Draw(run, "seconds to expiry")
		rapid.SyncTest(run, func(run *rapid.T) {
			now := time.Now()
			want := now.Add(time.Duration(seconds) * time.Second)
			raw, _ := codexAuthJSON(want.Unix())

			account, err := provider.Check(run.Context(), "", port.NewSecretValue([]byte(raw)))
			if err != nil || account.Name != "" || !account.Expires.Equal(want) {
				run.Fatal("the provider did not return only the expected expiry")
			}

			raw, _ = codexAuthJSON(now.Unix())
			account, err = provider.Check(run.Context(), "", port.NewSecretValue([]byte(raw)))
			failure, ok := errors.AsType[*port.SecretError](err)

			const claim = "tokens.access_token.exp "

			if !ok || failure.Code != port.SecretValueInvalid ||
				!strings.HasPrefix(failure.Detail, claim) || !account.Expires.IsZero() {
				run.Fatal("the provider did not reject an ended sign-in with a field error")
			}
		})
	})
}

func TestSignInNeedsDisk(t *testing.T) {
	temporary := socketFolder(t)
	t.Setenv("TMPDIR", temporary)

	var logs bytes.Buffer

	send, stop := startSignIns(t, &logs, "", secretstoretest.NewFake(0), nil, noProvider())

	status, answer := send(createRoute, signIn())
	if status != http.StatusServiceUnavailable ||
		!strings.Contains(answer, "secret-store-unavailable") ||
		!strings.Contains(answer, "only in memory") {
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

	log, files := slog.New(slog.NewTextHandler(&refused, nil)), filepath.Join(state, "*")
	before, _ := filepath.Glob(files)
	err := run(t.Context(), log, cfg, values, nil, provider(), nil)

	want := "uses the folder " + state + ": a second server needs its own AFAKT_STORAGE_ASSETS"
	if !errors.Is(err, ownership.ErrServerRunning) || !strings.Contains(fmt.Sprint(err), want) ||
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

	lock, err := folderLock(t.Context(), cfg)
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

	const good, symlink = "good", "link"

	cases := map[string]struct {
		prepare  func(store string) error
		noFolder bool
		postgres string
		wantErr  error
	}{
		good: {func(string) error { return nil }, false, "", nil},
		symlink: {func(store string) error {
			homes, target := filepath.Join(store, signInFolder), filepath.Join(root, "target")

			return errors.Join(os.Rename(homes, target), os.Symlink(target, homes))
		}, false, "", secret.ErrSecretStoreUnavailable},
		"open parent": {func(store string) error {
			return open(filepath.Dir(store))
		}, false, "", secrets.ErrOpenFolder},
		"open parent of a link": {func(store string) error {
			return errors.Join(
				os.Rename(store, moved+"/run"), os.Symlink("../moved/run", store), open(moved),
			)
		}, false, "", secrets.ErrOpenFolder},
		"postgres": {
			func(string) error { return nil }, false, "postgres://db", secrets.ErrPostgres,
		},
		"postgres no folder": {
			func(string) error { return nil }, true, "postgres://db", secrets.ErrPostgres,
		},
		"memory": {func(string) error { return nil }, true, "", secrets.ErrMemoryDatabase},
	}

	for name, test := range cases {
		store := filepath.Join(root, name, "run")
		left := filepath.Join(store, signInFolder, "home-left")
		requireOK(t, os.MkdirAll(left, private))
		requireOK(t, errors.Join(os.WriteFile(store+"/link.sock", nil, 0o600), test.prepare(store)))

		cfg, want := listenerConfig("", ""), "{}"
		if !test.noFolder {
			cfg.Folders.Store = store
		}

		cfg.PostgresURL = test.postgres

		if name == good {
			want = "{" + filepath.Dir(left) + "}"
		}

		checkSignInCase(t, name, name == good, name == symlink, cfg, root, store, left, want,
			test.wantErr)
	}
}

func checkSignInCase(
	t *testing.T, name string, isGood, isLink bool, cfg config.Config,
	root, store, left, want string, wantErr error,
) {
	t.Helper()

	var logs bytes.Buffer

	homes, gotErr := signInHomes(t.Context(), slog.New(slog.NewTextHandler(&logs, nil)), cfg)
	if fmt.Sprint(homes) != want || !errors.Is(gotErr, wantErr) {
		t.Errorf("%s: got %v, %v, want %s, %v", name, homes, gotErr, want, wantErr)
	}

	if isLink && errors.Is(gotErr, secrets.ErrOpenFolder) {
		t.Errorf("%s: symlink must not report ErrOpenFolder: %v", name, gotErr)
	}

	if gotErr != nil && strings.Contains(gotErr.Error(), root) {
		t.Errorf("%s: error must not contain path: %v", name, gotErr)
	}

	deletes := isGood || (cfg.PostgresURL != "" && cfg.Folders.Store != "")
	checkSignInLeft(t, name, deletes, cfg.Folders.Store != "", store, left, logs.String())
}

func checkSignInLeft(
	t *testing.T, name string, deletes, hasStore bool, store, left, text string,
) {
	t.Helper()

	_, err := os.Stat(left)
	_, linkErr := os.Stat(store + "/link.sock")

	if errors.Is(err, fs.ErrNotExist) != deletes || linkErr != nil {
		t.Errorf("%s: left %v, link %v", name, err, linkErr)
	}

	named := strings.Contains(text, "hold a token") && strings.Contains(text, filepath.Dir(left))
	if named != (!deletes && hasStore) || (deletes && text != "") {
		t.Errorf("%s: only a folder that stays is in the log: %s", name, text)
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
