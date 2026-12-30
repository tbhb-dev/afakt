// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/models"
	modelsserver "go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	secretsserver "go.tbhb.dev/afakt/internal/modules/secrets/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/egress"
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

func emptyEnv(string) (string, bool) { return "", false }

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
		audit:      nil,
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

	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		args := []string{"--data-dir=" + dataDir, testHealthFlag}
		done <- run(ctx, newTestProcess(args, io.Discard, writer, "test"), mods)
	}()

	return awaitHealthAddress(t, reader), done
}

func awaitHealthAddress(t *testing.T, reader io.Reader) string {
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

		if entry.Listener == healthListener && entry.Msg == "listening" && entry.Address != "" {
			// Drain remaining logs so the pipe writer never blocks.
			go func() { _, _ = io.Copy(io.Discard, reader) }()

			return entry.Address
		}
	}

	t.Fatalf("health listener did not start: %v", scanner.Err())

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

func TestShutdownOrder(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()
	apiSocket := filepath.Join(dir, apiSocketFile)
	slowGate := make(chan struct{})
	entered := make(chan struct{})

	var (
		lock  sync.Mutex
		order []string
	)

	record := func(event string) {
		lock.Lock()

		order = append(order, event)

		lock.Unlock()

		if event == "slow-entered" {
			close(entered)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	_, done := startServer(ctx, t, dir, testModule(slowGate, record))
	slowErr := sendSlowRequest(t.Context(), apiSocket)

	<-entered
	cancel()
	awaitStopping503(t.Context(), t, apiSocket)
	close(slowGate)

	err := <-slowErr
	if err != nil {
		t.Fatalf("open request failed during drain: %v", err)
	}

	if code := <-done; code != 0 {
		t.Fatalf("server exit = %d", code)
	}

	lock.Lock()
	got := slices.Clone(order)
	lock.Unlock()

	want := []string{"slow-entered", "slow-done", "module-stopped"}
	if !slices.Equal(got, want) {
		t.Errorf("shutdown order = %v, want %v", got, want)
	}
}

type fakeAuditLog struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (l *fakeAuditLog) AppendSecretAudit(_ context.Context, entry audit.Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.entries = append(l.entries, entry)

	return nil
}

func (*fakeAuditLog) HasSecretCreation(context.Context, string) (bool, error) { return false, nil }

func selfSignedCert(t *testing.T, host string) ([]byte, *ecdsa.PrivateKey, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || key == nil {
		t.Fatal(err)

		return nil, nil, nil
	}

	var (
		subject pkix.Name
		tmpl    x509.Certificate
	)

	subject.CommonName = host
	tmpl.SerialNumber = big.NewInt(1)
	tmpl.Subject = subject
	tmpl.DNSNames = []string{host}
	tmpl.NotBefore = time.Now().Add(-time.Hour)
	tmpl.NotAfter = time.Now().Add(time.Hour)
	tmpl.KeyUsage = x509.KeyUsageDigitalSignature
	tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(cert)

	return der, key, roots
}

func startTLSStandIn(
	t *testing.T, host string, handler http.HandlerFunc,
) (func(context.Context, string, string) (net.Conn, error), *x509.CertPool) {
	t.Helper()

	der, key, roots := selfSignedCert(t, host)

	var (
		leaf   tls.Certificate
		tlsCfg tls.Config
		srv    http.Server
	)

	leaf.Certificate = [][]byte{der}
	leaf.PrivateKey = key
	tlsCfg.MinVersion = tls.VersionTLS13
	tlsCfg.Certificates = []tls.Certificate{leaf}

	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tlsCfg)
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil, nil
	}

	srv.Handler = handler
	srv.ReadHeaderTimeout = time.Minute

	go func() { _ = srv.Serve(listener) }()

	t.Cleanup(func() { _ = srv.Close() })

	addr := listener.Addr().String()
	dialer := new(net.Dialer)

	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, "tcp", addr)
	}

	return dial, roots
}

func startServerWithLogs(
	ctx context.Context,
	t *testing.T,
	args []string,
	mods moduleSet,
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

func workloadHTTPClient(t *testing.T, proxy *afaktworkloadproxy.Module) *http.Client {
	t.Helper()

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(proxy.CertificatePEM()) {
		t.Fatal("failed to parse proxy certificate")
	}

	var transport http.Transport

	transport.DialTLSContext = func(ctx context.Context, _, address string) (net.Conn, error) {
		host, _, splitErr := net.SplitHostPort(address)
		if splitErr != nil {
			return nil, fmt.Errorf("split %q: %w", address, splitErr)
		}

		conn, dialErr := proxy.Dial(ctx, host, 443)
		if dialErr != nil {
			return nil, dialErr
		}

		var tlsCfg tls.Config

		tlsCfg.MinVersion = tls.VersionTLS13
		tlsCfg.RootCAs = roots
		tlsCfg.ServerName = host

		return tls.Client(conn, &tlsCfg), nil
	}
	t.Cleanup(transport.CloseIdleConnections)

	var client http.Client

	client.Transport = &transport
	client.Timeout = 30 * time.Second

	return &client
}

func sendWorkloadModelRequest(t *testing.T, linkSocket, profile string) (int, string) {
	t.Helper()

	proxy, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Log:        slog.New(slog.DiscardHandler),
		WorkloadID: "workload-1",
		Profile:    profile,
		Server: func(ctx context.Context) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", linkSocket)
		},
		Hosts: nil,
	})
	if err != nil || proxy == nil {
		t.Fatal(err)

		return 0, ""
	}

	proxyCtx, cancelProxy := context.WithCancel(t.Context())
	proxyDone := make(chan error, 1)

	go func() { proxyDone <- proxy.Run(proxyCtx) }()

	defer func() {
		cancelProxy()

		runErr := <-proxyDone
		if runErr != nil {
			t.Errorf("workload proxy: %v", runErr)
		}
	}()

	client := workloadHTTPClient(t, proxy)

	req, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost,
		"https://"+egress.ModelName+"/v1/messages",
		strings.NewReader(`{"stream":false}`),
	)
	if err != nil || req == nil {
		t.Fatal(err)

		return 0, ""
	}

	req.Header.Set("Authorization", "Bearer "+models.ModelPlaceholder)

	resp, err := client.Do(req)
	if err != nil || resp == nil {
		t.Fatal(err)

		return 0, ""
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	return resp.StatusCode, string(body)
}

func TestRefusesStartWithoutAudit(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()

	var stderr bytes.Buffer

	args := []string{"--data-dir=" + dir, testHealthFlag}
	status := run(t.Context(), newTestProcess(args, io.Discard, &stderr, "test"), defaultModules())

	if status == 0 || !strings.Contains(stderr.String(), errAuditUnavailable.Error()) {
		t.Fatalf("status=%d stderr=%q, want non-zero with %q",
			status, stderr.String(), errAuditUnavailable.Error())
	}
}

func runAndCheckModelRequest(
	t *testing.T,
	args []string,
	linkSocket string,
	mods moduleSet,
	arrived <-chan string,
	signIn string,
	label string,
	setup func(),
) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	readLog, done := startServerWithLogs(ctx, t, args, mods)

	if setup != nil {
		setup()
	}

	status, body := sendWorkloadModelRequest(t, linkSocket, string(models.ClaudeCode)+":try")
	if status != http.StatusOK || body != "data: OK" {
		t.Fatalf("%s request: %d %q", label, status, body)
	}

	if got := <-arrived; got != "Bearer "+signIn {
		t.Errorf("%s provider got Authorization %q, want %q", label, got, "Bearer "+signIn)
	}

	cancel()

	code := <-done
	logs := readLog()

	if code != 0 {
		t.Fatalf("%s server exit = %d (log=%s)", label, code, logs)
	}

	if strings.Contains(logs, signIn) {
		t.Errorf("%s server log contains secret value", label)
	}
}

func writeTestKeyFile(t *testing.T, dir string) string {
	t.Helper()

	keyFile := filepath.Join(dir, "secrets.key")
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("k"), 32))

	err := os.WriteFile(keyFile, []byte(key+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return keyFile
}

func wiredModuleSet(
	auditLog secretAuditLog,
	dial func(context.Context, string, string) (net.Conn, error),
	roots *x509.CertPool,
	onWired func(*secretsserver.Module, *modelsserver.Module),
) moduleSet {
	return moduleSet{
		migrations: defaultModules().migrations,
		audit:      auditLog,
		register: func(deps moduleDeps) (moduleHooks, error) {
			deps.modelsDial = dial
			deps.modelsRoots = roots

			secretsMod, modelsMod, hooks, wireErr := wireModules(deps)
			if wireErr != nil {
				return moduleHooks{}, wireErr
			}

			if onWired != nil {
				onWired(secretsMod, modelsMod)
			}

			return hooks, nil
		},
	}
}

func seedSecretAndProfile(
	t *testing.T,
	secretsMod *secretsserver.Module,
	modelsMod *modelsserver.Module,
	signIn string,
) {
	t.Helper()

	if secretsMod == nil || modelsMod == nil {
		t.Fatal("modules were not wired")

		return
	}

	record, err := secretsMod.CreateSecret(
		t.Context(), defaultProject, "claude", secrets.ClaudeCodeOAuthToken,
		secrets.TextData(secrets.ClaudeCodeOAuthToken.Field(), signIn), "uid:1000", true,
	)
	if err != nil {
		t.Fatalf("create secret: %v", err)
	}

	_, err = modelsMod.CreateProfile(
		t.Context(), defaultProject, string(models.ClaudeCode), "try", record.ID,
	)
	if err != nil {
		t.Fatalf("create profile: %v", err)
	}
}

func TestSecretsAndModelsWholeProgram(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	const signIn = "sk-ant-oat01-MADEUPmadeupMADEUPmadeupMADEUPmadeupMADEUP"

	dir := t.TempDir()
	keyFile := writeTestKeyFile(t, dir)
	arrived := make(chan string, 2)

	dial, roots := startTLSStandIn(t, "api.anthropic.com",
		func(writer http.ResponseWriter, req *http.Request) {
			arrived <- req.Header.Get("Authorization")

			_, _ = io.WriteString(writer, "data: OK")
		})

	auditLog := new(fakeAuditLog)
	args := []string{"--data-dir=" + dir, "--secrets-key-file=" + keyFile, testHealthFlag}
	linkSocket := filepath.Join(dir, linkSocketFile)

	var (
		firstSecrets *secretsserver.Module
		firstModels  *modelsserver.Module
	)

	firstMods := wiredModuleSet(auditLog, dial, roots,
		func(s *secretsserver.Module, m *modelsserver.Module) { firstSecrets, firstModels = s, m })

	runAndCheckModelRequest(t, args, linkSocket, firstMods, arrived, signIn, "first", func() {
		seedSecretAndProfile(t, firstSecrets, firstModels, signIn)
	})

	restartMods := wiredModuleSet(auditLog, dial, roots, nil)
	runAndCheckModelRequest(t, args, linkSocket, restartMods, arrived, signIn, "restarted", nil)
}
