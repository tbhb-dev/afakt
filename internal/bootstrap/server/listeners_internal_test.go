// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/driver/sockets"
)

// Capture the actual ephemeral ports without reserving and releasing a port.
type listenerLog struct {
	slog.Handler

	addresses chan string
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// socketFolder returns a private folder whose path is short enough for a socket.
func socketFolder(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, os.RemoveAll(folder)) })

	return folder
}

func (l listenerLog) Handle(ctx context.Context, record slog.Record) error {
	// First, because a test that has the addresses can read the log.
	err := l.Handler.Handle(ctx, record)

	if record.Message == "listening" {
		record.Attrs(func(attr slog.Attr) bool {
			if attr.Key == "address" {
				l.addresses <- attr.Value.String()
			}

			return true
		})
	}

	return err //nolint:wrapcheck // A test's handler.
}

func (l listenerLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	return listenerLog{l.Handler.WithAttrs(attrs), l.addresses}
}

const temporalAddress, temporalNamespace = "AFAKT_TEMPORAL_ADDRESS", "AFAKT_TEMPORAL_NAMESPACE"

// TestMain starts one Temporal for all servers. A server leaves its embedded one running
// until the process ends, and one for each took over a gigabyte of memory.
func TestMain(m *testing.M) {
	if os.Getenv(statusSocket) == "" {
		temporal := temporalserver.Start("test")

		err := errors.Join(os.Setenv(temporalAddress, temporal.GetFrontendHostPort()),
			os.Setenv(temporalNamespace, temporal.GetDefaultNamespace()))
		if err != nil {
			panic(err)
		}
	}

	os.Exit(m.Run())
}

func listenerConfig(host, socket string) config.Config {
	var unset config.Config

	addresses := unset.Addresses
	addresses.TemporalAddress = os.Getenv(temporalAddress)
	addresses.TemporalNamespace = os.Getenv(temporalNamespace)

	return config.Config{
		Addresses:            addresses,
		Folders:              unset.Folders,
		PostgresPasswordFile: "", NATSCredsFile: "", WebhookSecretFile: "",
		Version: "test",

		Port: 0, Source: "test", WorkerName: "",
		Server: config.Server{
			API: host, Socket: socket,
			UnauthenticatedBinds: []string{"loopback", "unix", "100.64.0.0/10"},
		},
	}
}

func wantStatus(t *testing.T, socket string, pid, requests int) {
	t.Helper()

	version := listenerConfig("", socket).Version
	client := serverapi.New(version, func() (string, error) { return socket, nil })
	want := ownership.ServerStatus{Version: version, PID: pid, Requests: requests}

	got, err := client.ServerStatus(t.Context())
	if err != nil || got != want {
		t.Errorf("status: got %+v, %v, want %+v", got, err, want)
	}
}

func TestAPIListeners(t *testing.T) {
	// Keep the socket path below the Unix address limit under Bazel.
	t.Setenv("TMPDIR", "/tmp")
	socket := filepath.Join(t.TempDir(), "api.sock")
	checkListeners(t, listenerConfig("127.0.0.1", socket), 2)

	_, err := os.Lstat(socket)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket after shutdown: %v, want file absent", err)
	}
}

func TestAPIListenerIPv6(t *testing.T) {
	t.Parallel()

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), "tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)

		return
	}

	err = listener.Close()
	if err != nil {
		t.Fatal(err)
	}

	checkListeners(t, listenerConfig("::1", ""), 1)
}

func checkListeners(t *testing.T, cfg config.Config, count int) {
	t.Helper()

	err := cfg.Server.Validate()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)

	addresses := make(chan string, count)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})

	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, log, cfg, httpapi.Checks{}, nil, nil,
			new(secrets.Creator), nil, new(httpapi.Requests), serverfiles.New(nil), nil,
			temporalserver.AgentStarter{Client: nil})
	}()

	defer func() {
		cancel()

		err := <-done
		if err != nil {
			t.Errorf("shutdown: %v", err)
		}
	}()

	seen := make(map[string]bool)

	for range count {
		select {
		case address := <-addresses:
			network := listenerNetwork(t, cfg.Server, address)
			if seen[network] {
				t.Fatalf("duplicate %s listener", network)
			}

			seen[network] = true
			probeListener(ctx, t, network, address)
		case <-ctx.Done():
			t.Fatalf("waiting for listeners: %v", ctx.Err())
		}
	}
}

func listenerNetwork(t *testing.T, server config.Server, address string) string {
	t.Helper()

	if address == server.Socket {
		return "unix"
	}

	host, _, err := net.SplitHostPort(address)
	if err != nil || host != server.API {
		t.Fatalf("unexpected API address %q", address)
	}

	return "tcp"
}

func probeListener(ctx context.Context, t *testing.T, network, address string) {
	t.Helper()

	var dialer net.Dialer

	var transport http.Transport

	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, address)
	}

	defer transport.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://localhost/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatalf("probe %s: %v", address, err)

		return
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("probe %s: %s", address, resp.Status)
	}
}

func TestRunRefusesWildcard(t *testing.T) {
	t.Parallel()

	addresses := make(chan string, 1)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	err := Run("")(ctx, log, listenerConfig("0.0.0.0", ""))
	if !errors.Is(err, config.ErrBind) {
		t.Errorf("Run: %v, want ErrBind", err)
	}

	select {
	case address := <-addresses:
		t.Errorf("refused listener started on %s", address)
	default:
	}
}

func TestReadiness(t *testing.T) {
	t.Parallel()

	for _, down := range []string{"temporal", "postgresql", "nats", ""} {
		checks := httpapi.Checks{}
		want := map[string]bool{}

		for _, name := range []string{"temporal", "postgresql", "nats"} {
			want[name] = name != down
			checks[name] = func(context.Context) bool { return name != down }
		}

		status := http.StatusOK
		if down != "" {
			status = http.StatusServiceUnavailable
		}

		response := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/readyz", nil)
		checks.Health(t.Context(), http.StatusServiceUnavailable)(response, request)

		var states map[string]bool

		err := json.Unmarshal(response.Body.Bytes(), &states)
		requireOK(t, err)

		if response.Code != status || !maps.Equal(states, want) {
			t.Fatalf("down %q: %d %v", down, response.Code, states)
		}
	}
}

// The server makes its own folder private before it looks for a leftover socket, and
// an error names the socket's path.
func TestSocketFolder(t *testing.T) {
	t.Parallel()

	runtime := filepath.Join(socketFolder(t), "run")
	requireOK(t, os.Mkdir(runtime, 0o755)) // #nosec G301 -- Exercise the repair.

	path := filepath.Join(runtime, "server.sock")
	cfg := listenerConfig("127.0.0.1", path)
	cfg.Folders.Runtime = runtime

	left, err := net.ListenUnix(unixNetwork, &net.UnixAddr{Name: path, Net: unixNetwork})
	requireOK(t, err)
	left.SetUnlinkOnClose(false)
	requireOK(t, left.Close())
	checkListeners(t, cfg, 2)

	info, err := os.Stat(runtime)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("folder after the start: %v, %v", info, err)
	}

	requireOK(t, os.WriteFile(path, nil, 0o600))

	err = serveAll(t.Context(), nil, []endpoint{{unixNetwork, path, nil}}, nil,
		serverfiles.New(nil))
	if !errors.Is(err, sockets.ErrNotSocket) || !strings.Contains(err.Error(), path) {
		t.Errorf("a file in the socket's place: %v", err)
	}
}

const statusSocket = "AFAKT_TEST_STATUS_SOCKET"

// Only a real process shows its own number, and leaves its socket when it's killed.
//
//nolint:paralleltest // Until it runs its program, a new process holds the sockets of other tests.
func TestServerStatus(t *testing.T) {
	// The test starts itself again as the server.
	if socket := os.Getenv(statusSocket); socket != "" {
		log := slog.New(slog.NewTextHandler(os.Stdout, nil))
		cfg := listenerConfig("127.0.0.1", socket)
		requireOK(t, serve(t.Context(), log, cfg, httpapi.Checks{}, nil, nil,
			new(secrets.Creator), nil, new(httpapi.Requests), serverfiles.New(nil), nil,
			temporalserver.AgentStarter{Client: nil}))

		return
	}

	socket := filepath.Join(socketFolder(t), "server.sock")

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	for range 2 {
		//nolint:gosec // This test binary.
		child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServerStatus$",
			"-test.timeout=1m")

		child.Env = append(os.Environ(), statusSocket+"="+socket)

		output, err := child.StdoutPipe()
		requireOK(t, err)
		requireOK(t, child.Start())

		lines := bufio.NewScanner(output)
		for lines.Scan() && !strings.Contains(lines.Text(), "address="+socket) {
			t.Log(lines.Text())
		}

		wantStatus(t, socket, child.Process.Pid, 0)
		requireOK(t, child.Process.Kill())

		_ = child.Wait() // Reports the kill.
	}
}

func TestStatusCount(t *testing.T) {
	t.Parallel()

	socket := filepath.Join(socketFolder(t), "server.sock")
	addresses := make(chan string, 2)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})
	tcp := serveSecrets(t, log, addresses, socket, nil, nil)

	status, body := caller(t, "tcp", tcp)("GET /api/v1/server", "")
	if status != http.StatusForbidden || !strings.Contains(body, "not-allowed") {
		t.Errorf("over TCP: %d %s", status, body)
	}

	wantStatus(t, socket, os.Getpid(), 0)

	finish := halfWebhook(t, tcp)
	wantStatus(t, socket, os.Getpid(), 1)
	finish()
	wantStatus(t, socket, os.Getpid(), 0)
}

// halfWebhook returns once the server works on a webhook that has sent half its
// body. The function that it returns sends the rest, expects the answer, and returns
// what reads the connection. All of that has five seconds, as on the server.
func halfWebhook(t *testing.T, tcp string) func() *bufio.Reader {
	t.Helper()

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", tcp)
	if err != nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() { _ = conn.Close() })
	requireOK(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	answers := bufio.NewReader(conn)
	expect := func(send string, want int) {
		t.Helper()

		_, err := io.WriteString(conn, send)
		requireOK(t, err)

		answer, err := http.ReadResponse(answers, nil)
		requireOK(t, err)
		requireOK(t, answer.Body.Close())

		if answer.StatusCode != want {
			t.Errorf("webhook: %s, want %d", answer.Status, want)
		}
	}

	// The server asks for the body once the webhook reads it.
	expect("POST /webhooks/github HTTP/1.1\r\nHost: afakt\r\nX-Hub-Signature-256: wrong\r\n"+
		"Expect: 100-continue\r\nContent-Length: 4\r\n\r\n", http.StatusContinue)

	_, err = io.WriteString(conn, "{}")
	requireOK(t, err)

	return func() *bufio.Reader {
		expect("{}", http.StatusUnauthorized)

		return answers
	}
}

//nolint:paralleltest // The signal reaches the server of each test in this process.
func TestSIGHUPWaitsForRequest(t *testing.T) {
	// This also keeps a signal after the server's end from ending the test.
	hangups := make(chan os.Signal, 1)
	signal.Notify(hangups, syscall.SIGHUP)
	t.Cleanup(func() { signal.Stop(hangups) })

	socket := filepath.Join(socketFolder(t), "server.sock")
	addresses := make(chan string, 2)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})
	tcp := serveSecrets(t, log, addresses, socket, nil, nil) // Its cleanup checks the end.
	finish := halfWebhook(t, tcp)

	self, err := os.FindProcess(os.Getpid())
	requireOK(t, err)

	for range 2 {
		requireOK(t, self.Signal(syscall.SIGHUP))
		<-hangups
	}

	status, body := caller(t, "tcp", tcp)("GET /api/v1/health", "")
	if status != http.StatusOK {
		t.Errorf("another request after SIGHUP: %d %s", status, body)
	}

	wantStatus(t, socket, os.Getpid(), 1)

	// A server that goes on keeps the connection for longer than the reader waits.
	_, err = finish().ReadByte()
	if !errors.Is(err, io.EOF) {
		t.Errorf("the server goes on without a request: %v", err)
	}
}
