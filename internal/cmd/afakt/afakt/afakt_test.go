// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/cmd/afakt/afakt"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

func TestVersion(t *testing.T) {
	t.Setenv("AFAKT_SERVER_PORT", "invalid")
	t.Setenv("AFAKT_CONFIG", t.TempDir())

	for _, arg := range []string{"--version", "version"} {
		var stdout, stderr strings.Builder

		build := afakt.BuildInfo{Version: "v1.2.3"}

		code := afakt.Main(t.Context(), build, []string{arg}, &stdout, &stderr)
		if code != 0 || stdout.String() != "v1.2.3\n" || stderr.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", arg, code, &stdout, &stderr)
		}
	}
}

func startWorker(ctx context.Context, t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithCancel(ctx)
	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		args := []string{"worker", "start", "--port=0", "--no-user-config"}
		done <- afakt.Main(ctx, afakt.BuildInfo{Version: "dev"}, args, io.Discard, writer)
	}()

	t.Cleanup(func() {
		cancel()

		_ = reader.Close()

		if code := <-done; code != 0 {
			t.Errorf("exit %d", code)
		}
	})

	entry, _, err := testkit.AwaitTCP(reader)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Service != "worker" || entry.Source != "--port" {
		t.Fatalf("unexpected startup: %+v", entry)
	}

	_, err = testkit.Get(ctx, entry.Address, "/healthz")
	if err != nil {
		t.Error(err)
	}
}

func TestWorker(t *testing.T) {
	for _, key := range []string{
		"CONFIG", "POSTGRES_URL", "NATS_URL", "TEMPORAL_ADDRESS", "TEMPORAL_NAMESPACE",
	} {
		t.Setenv("AFAKT_"+key, "")
	}

	t.Setenv("AFAKT_NO_USER_CONFIG", "true")

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)

	startWorker(ctx, t)
}

// No program is beside this test. With one, the test would become the server.
func TestMissingServer(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	build := afakt.BuildInfo{Version: "dev"}

	code := afakt.Main(t.Context(), build, []string{"server", "start"}, &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 ||
		!strings.HasPrefix(stderr.String(), "error: failure: afakt-server is missing from ") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
	}
}

// Main gives its version to the client, which compares it with the server's after an
// answer that it can't read.
func TestOlderServer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the server has no Unix socket on Windows")
	}

	dir, err := os.MkdirTemp("/tmp", "afakt-") //nolint:usetesting // Short socket path.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	socket, file := filepath.Join(dir, "s"), filepath.Join(dir, "afakt.toml")
	t.Setenv("AFAKT_CONFIG", file)

	err = os.WriteFile(file, []byte("[server]\nsocket = '"+socket+"'\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	// It has no other route.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/server", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"version":"v0.1.0-dev.9+abc","pid":4711,"requests":0}`)
	})

	server := httptest.NewUnstartedServer(mux)
	_ = server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	var stdout, stderr strings.Builder

	build := afakt.BuildInfo{Version: "v0.1.0-dev.10+def"}
	args := []string{"llm", "profile", "create", "claude-code", "primary"}
	code := afakt.Main(t.Context(), build, args, &stdout, &stderr)

	const want = "error: version-mismatch: The running afakt server (v0.1.0-dev.9+abc) is older " +
		"than this afakt (v0.1.0-dev.10+def). Stop the server, which is process 4711, and start " +
		"it again: afakt server start\n"
	if code != 1 || stdout.Len() != 0 || stderr.String() != want {
		t.Errorf("exit %d, stdout %q, stderr %q, want %q", code, &stdout, &stderr, want)
	}
}
