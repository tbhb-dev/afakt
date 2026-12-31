// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/github"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const (
	testDataDirFlag = "--data-dir=/tmp/af"
	testHealthFlag  = "--health-address=127.0.0.1:0"
	healthListener  = "health"
)

var errUnexpectedResponse = errors.New("unexpected response")

type cliCase struct {
	name     string
	version  string
	args     []string
	status   int
	stdout   string
	stderrIn string
}

func cliCases() []cliCase {
	dir := testDataDirFlag

	return []cliCase{
		{"explicit version", "v1.2.3", []string{"--version"}, 0, "v1.2.3\n", ""},
		{"default version", "", []string{"--version"}, 0, "dev\n", ""},
		{"unknown flag", "", []string{"--bad"}, 1, "", "error: usage: unknown flag: --bad"},
		{"missing data dir", "", nil, 1, "", "a data folder is required"},
		{"relative data dir", "", []string{"--data-dir=rel"}, 1, "", "must be an absolute path"},
		{"bad log level", "", []string{dir, "--log-level=verbose"}, 1, "", "log level"},
		{"bad log format", "", []string{dir, "--log-format=yaml"}, 1, "", "log format"},
		{"bad health addr", "", []string{dir, "--health-address=nope"}, 1, "", "health"},
	}
}

// emptyEnv has only an empty configuration file, so that no test reads the computer's.
func emptyEnv(name string) (string, bool) { return envLookup(nil)(name) }

func TestCLI(t *testing.T) {
	t.Parallel()

	for _, test := range cliCases() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer

			proc := newTestProcess(test.args, &stdout, &stderr, test.version)

			got := run(t.Context(), proc, defaultModules())
			if got != test.status {
				t.Errorf("status = %d, want %d (stderr=%q)", got, test.status, stderr.String())
			}

			if stdout.String() != test.stdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), test.stdout)
			}

			if test.stderrIn != "" && !strings.Contains(stderr.String(), test.stderrIn) {
				t.Errorf("stderr = %q, want substring %q", stderr.String(), test.stderrIn)
			}

			if test.stderrIn == "" && stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
		})
	}
}

func newTestProcess(args []string, stdout, stderr io.Writer, version string) cli.Process {
	var proc cli.Process

	proc.Args = args
	proc.Stdout = stdout
	proc.Stderr = stderr
	proc.LookupEnv = emptyEnv
	proc.Version = version

	return proc
}

// envLookup looks up env. Without a configuration file there, it names an empty one.
func envLookup(env map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := env[name]
		if !ok && name == configEnv {
			return os.DevNull, true
		}

		return value, ok
	}
}

func assertDefaultConfig(t *testing.T, cfg serverConfig) {
	t.Helper()

	if cfg.dataDir != "/tmp/af" || cfg.healthAddress != defaultHealthAddress ||
		cfg.secretKeyFile != "" ||
		cfg.logLevel != slog.LevelInfo || cfg.logFormat != defaultLogFormat ||
		cfg.github != github.DefaultConfig() ||
		cfg.temporalAddress != "" || cfg.temporalNamespace != "" ||
		!reflect.DeepEqual(cfg.web, defaultWebConfig()) {
		t.Fatalf("old env leaked into config: %+v", cfg)
	}
}

func loadWithEnv(args []string, env map[string]string) (serverConfig, error) {
	proc := newTestProcess(args, io.Discard, io.Discard, "test")
	proc.LookupEnv = envLookup(env)

	cfg, _, err := load(proc)

	return cfg, err
}

func presentServerEnv() map[string]string {
	oldKeyPath := filepath.Join(string(filepath.Separator)+"tmp", "old-key")
	oldKeyEnv := "AFAKT_SECRET_" + "KEY_FILE"
	oldWebhookKeyEnv := "AFAKT_WEBHOOKS_GITHUB_" + "SECRET_FILE"

	return map[string]string{
		"AFAKT_STORAGE_ASSETS":               "/tmp/old-afakt",
		"AFAKT_HEALTH_ADDRESS":               "127.0.0.1:9999",
		oldKeyEnv:                            oldKeyPath,
		oldWebhookKeyEnv:                     oldKeyPath,
		"AFAKT_CONFIG":                       oldKeyPath,
		"AFAKT_SERVER_UNAUTHENTICATED_BINDS": "0.0.0.0",
		"AFAKT_LOG_LEVEL":                    "debug",
		"AFAKT_LOG_FORMAT":                   "text",
		"AFAKT_TEMPORAL_ADDRESS":             "127.0.0.1:7233",
		"AFAKT_TEMPORAL_NAMESPACE":           "afakt",
	}
}

func TestIgnoresPresentServerEnv(t *testing.T) {
	t.Parallel()

	const textFormat = "text"

	oldEnv := presentServerEnv()

	_, err := loadWithEnv(nil, oldEnv)
	if !errors.Is(err, errMissingDataDir) {
		t.Fatalf("without --data-dir and with AFAKT_STORAGE_ASSETS: err = %v, want %v",
			err, errMissingDataDir)
	}

	cfg, err := loadWithEnv([]string{testDataDirFlag}, oldEnv)
	if err != nil {
		t.Fatalf("load with old env: %v", err)
	}

	assertDefaultConfig(t, cfg)

	nextKeyPath := filepath.Join(string(filepath.Separator)+"tmp", "next-key")
	both := map[string]string{
		dataDirEnv:           "/tmp/next-af",
		healthAddressEnv:     "127.0.0.1:8081",
		secretKeyFileEnv:     nextKeyPath,
		logLevelEnv:          "warn",
		logFormatEnv:         textFormat,
		temporalAddressEnv:   "127.0.0.1:17233",
		temporalNamespaceEnv: "custom-next",
	}
	maps.Copy(both, oldEnv)

	cfg, err = loadWithEnv(nil, both)
	if err != nil {
		t.Fatalf("load with AFAKT_NEXT_* env: %v", err)
	}

	want := serverConfig{
		dataDir:           "/tmp/next-af",
		healthAddress:     "127.0.0.1:8081",
		secretKeyFile:     nextKeyPath,
		logLevel:          slog.LevelWarn,
		logFormat:         textFormat,
		github:            github.DefaultConfig(),
		temporalAddress:   "127.0.0.1:17233",
		temporalNamespace: "custom-next",
		web:               defaultWebConfig(),
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("AFAKT_NEXT_* config = %+v, want %+v", cfg, want)
	}
}

func probeMigrations() fs.FS {
	const (
		sqliteMigration = `-- +goose Up
CREATE TABLE probe_notes (
	id INTEGER PRIMARY KEY,
	note TEXT NOT NULL
);
`
		pgMigration = `-- +goose Up
CREATE TABLE probe_notes (
	id BIGINT PRIMARY KEY,
	note TEXT NOT NULL
);
`
	)

	var (
		sqliteFile fstest.MapFile
		pgFile     fstest.MapFile
	)

	sqliteFile.Data = []byte(sqliteMigration)
	pgFile.Data = []byte(pgMigration)

	return fstest.MapFS{
		"sqlite/20261230120000_probe_notes.sql":     &sqliteFile,
		"postgresql/20261230120000_probe_notes.sql": &pgFile,
	}
}

func registerProbeNoteRoutes(apiMux *http.ServeMux, databaseDB *database.DB) {
	handle := databaseDB.For("probe")

	apiMux.HandleFunc("POST /probe/note", func(writer http.ResponseWriter, req *http.Request) {
		note := req.URL.Query().Get("text")

		err := saveProbeNote(req.Context(), handle, note)
		if err != nil {
			http.Error(writer, err.Error(), http.StatusInternalServerError)

			return
		}

		writer.WriteHeader(http.StatusCreated)
	})

	apiMux.HandleFunc("GET /probe/note", func(writer http.ResponseWriter, req *http.Request) {
		note, err := readProbeNote(req.Context(), handle)
		if err != nil {
			http.Error(writer, err.Error(), http.StatusInternalServerError)

			return
		}

		_, _ = io.WriteString(writer, note)
	})
}

func saveProbeNote(ctx context.Context, handle *database.Handle, note string) error {
	return handle.InTx(ctx, func(txCtx context.Context) error {
		querier, err := handle.Querier(txCtx)
		if err != nil {
			return err
		}

		const query = `INSERT INTO probe_notes (id, note) VALUES (1, ?)
			ON CONFLICT(id) DO UPDATE SET note = excluded.note`

		_, err = querier.ExecContext(txCtx, query, note)

		return err
	})
}

func readProbeNote(ctx context.Context, handle *database.Handle) (string, error) {
	querier, err := handle.Querier(ctx)
	if err != nil {
		return "", err
	}

	var note string

	const query = `SELECT note FROM probe_notes WHERE id = 1`

	err = querier.QueryRowContext(ctx, query).Scan(&note)
	if err != nil {
		return "", fmt.Errorf("read probe note: %w", err)
	}

	return note, nil
}

func testModule(slowGate <-chan struct{}, events func(string)) moduleSet {
	return moduleSet{
		migrations: []fs.FS{probeMigrations()},
		register: func(deps moduleDeps) (moduleHooks, error) {
			registerProbeNoteRoutes(deps.apiMux, deps.db)
			registerSlowRoute(deps.apiMux, slowGate, events)
			registerLinkRoute(deps.linkMux, deps.bus.Connected)

			deps.health.Ready("probe", func(context.Context) bool { return true })

			return moduleHooks{
				starts: nil,
				runners: []runnerFunc{func(ctx context.Context) error {
					<-ctx.Done()

					if events != nil {
						events("module-stopped")
					}

					return nil
				}},
				linkStreams: nil,
			}, nil
		},
	}
}

func registerSlowRoute(
	apiMux *http.ServeMux, slowGate <-chan struct{}, events func(string),
) {
	apiMux.HandleFunc("GET /probe/slow", func(writer http.ResponseWriter, _ *http.Request) {
		if events != nil {
			events("slow-entered")
		}

		if slowGate != nil {
			<-slowGate
		}

		if events != nil {
			events("slow-done")
		}

		_, _ = io.WriteString(writer, "slow-ok")
	})
}

func registerLinkRoute(
	linkMux *http.ServeMux, connected func(context.Context) bool,
) {
	linkMux.HandleFunc("GET /probe/link", func(writer http.ResponseWriter, req *http.Request) {
		checkCtx, cancel := context.WithTimeout(req.Context(), time.Second)
		defer cancel()

		if !connected(checkCtx) {
			http.Error(writer, "bus disconnected", http.StatusServiceUnavailable)

			return
		}

		_, _ = io.WriteString(writer, "link-ok")
	})
}

func startServer(
	ctx context.Context,
	t *testing.T,
	dataDir string,
	mods moduleSet,
) (string, <-chan int) {
	t.Helper()

	reader, done := launchTestServer(ctx, dataDir, mods, emptyEnv)

	return awaitHealthAddress(t, reader), done
}

func launchTestServer(
	ctx context.Context, dataDir string, mods moduleSet, lookup func(string) (string, bool),
) (*io.PipeReader, <-chan int) {
	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		args := []string{"--data-dir=" + dataDir, testHealthFlag}
		proc := newTestProcess(args, io.Discard, writer, "test")
		proc.LookupEnv = lookup

		done <- run(ctx, proc, mods)
	}()

	return reader, done
}

func awaitHealthAddress(t *testing.T, reader io.Reader) string {
	t.Helper()

	return awaitAddress(t, reader, healthListener, "listening")
}

func awaitAddress(t *testing.T, reader io.Reader, listener, message string) string {
	t.Helper()

	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		var entry struct {
			Listener string `json:"listener"`
			Msg      string `json:"msg"`
			Address  string `json:"address"`
		}

		err := json.Unmarshal(scanner.Bytes(), &entry)
		if err != nil {
			continue
		}

		if entry.Listener == listener && entry.Msg == message && entry.Address != "" {
			// Drain remaining logs so the pipe writer never blocks.
			go func() { _, _ = io.Copy(io.Discard, reader) }()

			return entry.Address
		}
	}

	t.Fatalf("listener did not log %q: %v", message, scanner.Err())

	return ""
}

func unixClient(socket string) *http.Client {
	dialer := new(net.Dialer)
	dialer.Timeout = 5 * time.Second

	transport := new(http.Transport)
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, "unix", socket)
	}

	client := new(http.Client)
	client.Timeout = 10 * time.Second
	client.Transport = transport

	return client
}

func tcpClient() *http.Client {
	client := new(http.Client)
	client.Timeout = 5 * time.Second

	return client
}

func doRequest(t *testing.T, client *http.Client, method, url string) (int, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, url, nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.Do(req)
	if err != nil || resp == nil {
		t.Fatalf("do %s %s: resp=%v err=%v", method, url, resp, err)

		return 0, ""
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	return resp.StatusCode, string(body)
}

func assertPrivatePaths(t *testing.T, dataDir, apiSocket, linkSocket string) {
	t.Helper()

	for _, socket := range []string{apiSocket, linkSocket} {
		info, err := os.Stat(socket)
		if err != nil || info == nil {
			t.Fatalf("stat %s: info=%v err=%v", socket, info, err)

			return
		}

		if info.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %o, want 600", socket, info.Mode().Perm())
		}
	}

	info, err := os.Stat(dataDir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("data dir mode = %v, err = %v; want 700", info, err)
	}

	_, err = os.Stat(filepath.Join(dataDir, natsDirName))
	if err != nil {
		t.Errorf("nats directory missing: %v", err)
	}
}

func assertReady(t *testing.T, client *http.Client, healthAddr string) {
	t.Helper()

	status, body := doRequest(t, client, http.MethodGet, "http://"+healthAddr+"/healthz")
	if status != http.StatusOK || !strings.Contains(body, `"status":"ok"`) {
		t.Fatalf("GET /healthz = %d %q", status, body)
	}

	status, body = doRequest(t, client, http.MethodGet, "http://"+healthAddr+"/readyz")
	if status != http.StatusOK {
		t.Fatalf("GET /readyz = %d %q", status, body)
	}

	var ready map[string]bool

	err := json.Unmarshal([]byte(body), &ready)
	if err != nil {
		t.Fatalf("decode /readyz %q: %v", body, err)
	}

	for _, name := range []string{"database", "nats", "probe"} {
		if !ready[name] {
			t.Errorf("/readyz[%q] = false, got %v", name, ready)
		}
	}
}

func assertRoutes(t *testing.T, apiSocket, linkSocket string) {
	t.Helper()

	status, body := doRequest(t, unixClient(apiSocket), http.MethodGet, "http://unix/probe/note")
	if status != http.StatusOK || body != "hello" {
		t.Fatalf("GET /probe/note = %d %q, want 200 hello", status, body)
	}

	status, body = doRequest(t, unixClient(linkSocket), http.MethodGet, "http://unix/probe/link")
	if status != http.StatusOK || body != "link-ok" {
		t.Fatalf("GET /probe/link = %d %q, want 200 link-ok", status, body)
	}
}

func TestServerLifecycle(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()
	apiSocket := filepath.Join(dir, apiSocketFile)
	linkSocket := filepath.Join(dir, linkSocketFile)

	ctx1, cancel1 := context.WithCancel(t.Context())
	defer cancel1()

	healthAddr1, done1 := startServer(ctx1, t, dir, testModule(nil, nil))
	assertPrivatePaths(t, dir, apiSocket, linkSocket)

	status, body := doRequest(
		t, unixClient(apiSocket), http.MethodPost, "http://unix/probe/note?text=hello",
	)
	if status != http.StatusCreated {
		t.Fatalf("POST /probe/note = %d %q", status, body)
	}

	assertRoutes(t, apiSocket, linkSocket)
	assertReady(t, tcpClient(), healthAddr1)

	var secondStderr bytes.Buffer

	args := []string{"--data-dir=" + dir, testHealthFlag}
	secondStatus := run(
		t.Context(), newTestProcess(args, io.Discard, &secondStderr, "test"),
		testModule(nil, nil),
	)

	if secondStatus == 0 ||
		!strings.Contains(secondStderr.String(), "another afakt server uses the folder") {
		t.Fatalf("second server: status=%d stderr=%q", secondStatus, secondStderr.String())
	}

	cancel1()

	if code := <-done1; code != 0 {
		t.Fatalf("first server exit = %d", code)
	}

	ctx2, cancel2 := context.WithCancel(t.Context())
	defer cancel2()

	healthAddr2, done2 := startServer(ctx2, t, dir, testModule(nil, nil))
	assertRoutes(t, apiSocket, linkSocket)
	assertReady(t, tcpClient(), healthAddr2)

	cancel2()

	if code := <-done2; code != 0 {
		t.Fatalf("restarted server exit = %d", code)
	}
}

func sendSlowRequest(ctx context.Context, apiSocket string) <-chan error {
	slowErr := make(chan error, 1)

	go func() {
		client := unixClient(apiSocket)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://unix/probe/slow", nil)
		if err != nil {
			slowErr <- err

			return
		}

		resp, err := client.Do(req)
		if err != nil || resp == nil {
			slowErr <- errors.Join(err, errUnexpectedResponse)

			return
		}
		defer func() { _ = resp.Body.Close() }()

		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK || string(body) != "slow-ok" {
			slowErr <- errors.Join(
				err, fmt.Errorf("%w: %d %q", errUnexpectedResponse, resp.StatusCode, body),
			)

			return
		}

		slowErr <- nil
	}()

	return slowErr
}

func awaitStopping503(ctx context.Context, t *testing.T, apiSocket string) {
	t.Helper()

	client := unixClient(apiSocket)
	deadline := time.Now().Add(5 * time.Second)

	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://unix/probe/note", nil)
		if err != nil {
			t.Fatal(err)
		}

		resp, err := client.Do(req)
		if err == nil && resp != nil {
			_ = resp.Body.Close()

			if resp.StatusCode == http.StatusServiceUnavailable {
				return
			}
		}

		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for 503 during shutdown")
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// askHealth asks /healthz as the watchdog does: it wants the status 200 and this process.
func askHealth(ctx context.Context, address string) error {
	url := "http://" + address + "/healthz"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return errors.Join(err)
	}

	resp, err := tcpClient().Do(req)
	if err != nil || resp == nil {
		return errors.Join(err, errUnexpectedResponse)
	}
	defer func() { _ = resp.Body.Close() }()

	var answer struct {
		PID int `json:"pid"`
	}

	err = json.NewDecoder(resp.Body).Decode(&answer)
	if err != nil || resp.StatusCode != http.StatusOK || answer.PID != os.Getpid() {
		return errors.Join(
			err,
			fmt.Errorf("%w: %d, process %d", errUnexpectedResponse, resp.StatusCode, answer.PID),
		)
	}

	return nil
}

func TestShutdownOrder(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()
	apiSocket := filepath.Join(dir, apiSocketFile)
	slowGate := make(chan struct{})
	entered := make(chan struct{})

	var (
		lock       sync.Mutex
		order      []string
		healthAddr string
		atStop     error
	)

	record := func(event string) {
		lock.Lock()

		order = append(order, event)

		lock.Unlock()

		switch event {
		case "slow-entered":
			close(entered)
		case "module-stopped":
			// A module saves here, so the watchdog must still get an answer.
			atStop = askHealth(t.Context(), healthAddr)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	healthAddr, done := startServer(ctx, t, dir, testModule(slowGate, record))
	slowErr := sendSlowRequest(t.Context(), apiSocket)

	<-entered
	cancel()
	awaitStopping503(t.Context(), t, apiSocket)
	close(slowGate)

	err := <-slowErr
	if err != nil {
		t.Fatalf("open request failed during drain: %v", err)
	}

	if code := <-done; code != 0 || atStop != nil {
		t.Fatalf("server exit = %d, health while the modules stop: %v", code, atStop)
	}

	lock.Lock()
	got := slices.Clone(order)
	lock.Unlock()

	want := []string{"slow-entered", "slow-done", "module-stopped"}
	if !slices.Equal(got, want) {
		t.Errorf("shutdown order = %v, want %v", got, want)
	}
}

func startServerWithLogs(
	ctx context.Context, t *testing.T, args []string, mods moduleSet,
) (func() string, <-chan int) {
	t.Helper()

	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		done <- run(ctx, newTestProcess(args, io.Discard, writer, "test"), mods)
	}()

	return captureLogsUntilReady(t, reader), done
}

func captureLogsUntilReady(t *testing.T, reader io.Reader) func() string {
	t.Helper()

	var (
		logMu  sync.Mutex
		logBuf bytes.Buffer
	)

	record := func(line []byte) {
		logMu.Lock()
		_, _ = logBuf.Write(line)
		_ = logBuf.WriteByte('\n')
		logMu.Unlock()
	}

	scanner := bufio.NewScanner(reader)
	ready := false

	for scanner.Scan() {
		line := scanner.Bytes()
		record(line)

		if isHealthListening(line) {
			ready = true

			break
		}
	}

	if !ready {
		t.Fatalf("health listener did not start (err=%v, log=%s)", scanner.Err(), logBuf.String())
	}

	logDone := make(chan struct{})

	go func() {
		defer close(logDone)

		for scanner.Scan() {
			record(scanner.Bytes())
		}
	}()

	return func() string {
		<-logDone

		logMu.Lock()
		defer logMu.Unlock()

		return logBuf.String()
	}
}

func isHealthListening(line []byte) bool {
	var entry struct {
		Listener string `json:"listener"`
		Msg      string `json:"msg"`
		Address  string `json:"address"`
	}

	err := json.Unmarshal(line, &entry)
	if err != nil {
		return false
	}

	return entry.Listener == healthListener && entry.Msg == "listening" && entry.Address != ""
}
