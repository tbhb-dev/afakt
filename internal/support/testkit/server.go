// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testkit

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// OldServer runs a stand-in for an afakt server that's too old to have any route but the
// one for its status. It returns the path of a configuration with the server's socket.
func OldServer(t *testing.T, version string) string {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("the server has no Unix socket on Windows")
	}

	dir, dirErr := os.MkdirTemp("/tmp", "afakt-") //nolint:usetesting // Short socket path.

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	socket, file := filepath.Join(dir, "s"), filepath.Join(dir, "afakt.toml")
	//nolint:mnd // Only its owner reads it.
	fileErr := os.WriteFile(file, []byte("[server]\nsocket = '"+socket+"'\n"), 0o600)

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)

	err = errors.Join(dirErr, fileErr, err)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/server", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"version":"`+version+`","pid":4711,"requests":0}`)
	})

	server := httptest.NewUnstartedServer(mux)
	_ = server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	return file
}
