// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// The linked program names the version of a server that has none of its routes.
func TestOlderServer(t *testing.T) {
	t.Parallel()

	if isWindows {
		t.Skip("the server has no Unix socket on Windows")
	}

	folder := shortFolder(t)
	socket, file := filepath.Join(folder, "s"), filepath.Join(folder, "afakt.toml")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)

	err = errors.Join(err, os.WriteFile(file, []byte("[server]\nsocket = '"+socket+"'\n"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/server", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"version":"v0.0.1","pid":4711,"requests":0}`)
	})

	server := httptest.NewUnstartedServer(mux)
	_ = server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	binary := testkit.Binary(t, os.Getenv("AFAKT_TEST_BINARY"))
	//nolint:gosec // Bazel supplies this path.
	cmd := exec.CommandContext(t.Context(), binary,
		"llm", "profile", "create", "claude-code", "primary")
	cmd.Env = []string{"AFAKT_CONFIG=" + file, "HOME=" + folder}

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()

	const (
		start = "error: version-mismatch: The running afakt server (v0.0.1) "
		end   = " Stop the server, which is process 4711, and start it again: afakt server start\n"
	)

	// With a build label, afakt also knows which one is older.
	if cmd.ProcessState.ExitCode() != 1 || stdout.Len() != 0 ||
		!strings.HasPrefix(stderr.String(), start) ||
		!strings.HasSuffix(stderr.String(), end) {
		t.Errorf("got %v, stdout %q, stderr %q", err, &stdout, &stderr)
	}
}
