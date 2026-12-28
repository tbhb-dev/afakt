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
	"go.tbhb.dev/afakt/internal/adapter/inbound/webhook"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/driver/sockets"
)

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

// testAPI is the API as the root builds it, with nothing behind its routes.
func testAPI(ctx context.Context, log *slog.Logger, cfg config.Config) *httpapi.Server {
	api := newAPI(cfg, serverfiles.New(nil))
	api.Webhook = webhook.Handler(ctx, log, nil)

	return api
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
	go func() { done <- testAPI(ctx, log, cfg).Serve(ctx, log) }()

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

	log := slog.New(slog.DiscardHandler)

	err = testAPI(t.Context(), log, cfg).Serve(t.Context(), log)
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
		requireOK(t, testAPI(t.Context(), log, cfg).Serve(t.Context(), log))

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
