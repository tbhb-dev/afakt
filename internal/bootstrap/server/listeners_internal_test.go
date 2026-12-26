// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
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

func listenerConfig(host, socket string) config.Config {
	var addresses config.Addresses

	var folders config.Folders

	return config.Config{
		Addresses:            addresses,
		Folders:              folders,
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
	want := port.ServerStatus{Version: version, PID: pid, Requests: requests}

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
			new(secrets.Creator), nil, new(httpapi.Requests), serverfiles.New(nil), nil, nil)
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

	err := Run(nil)(ctx, log, listenerConfig("0.0.0.0", ""))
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
