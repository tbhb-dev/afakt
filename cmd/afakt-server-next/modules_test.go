// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/callerstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder/shortfoldertest"
)

var (
	errModuleStartFailed = errors.New("module start boom")
	errStopNotCanceled   = errors.New("stop expected a canceled context")
)

func assertDefaultReady(t *testing.T, healthAddr string) {
	t.Helper()

	client := tcpClient()

	status, body := doRequest(t, client, http.MethodGet, "http://"+healthAddr+"/healthz")
	if status != http.StatusOK {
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

	for _, name := range []string{"database", "nats", "temporal"} {
		if !ready[name] {
			t.Errorf("/readyz[%q] = false, got %v", name, ready)
		}
	}
}

// assertMigrated fails unless the database has the tables of the history and the outbox.
func assertMigrated(t *testing.T, dbPath string) {
	t.Helper()

	inspect := databasetest.OpenSQL(t, "sqlite", dbPath+"?_pragma=busy_timeout(5000)")

	for _, query := range []string{
		`SELECT count(*) FROM record_revisions`,
		`SELECT count(*) FROM outbox_messages`,
		`SELECT count(*) FROM audit_events`,
		`SELECT count(*) FROM projects`,
		`SELECT count(*) FROM secrets`,
		`SELECT count(*) FROM secret_values`,
		`SELECT count(*) FROM llm_profiles`,
		`SELECT count(*) FROM forge_providers`,
		`SELECT count(*) FROM forge_connections`,
		`SELECT count(*) FROM integrations`,
		`SELECT count(*) FROM repositories`,
		`SELECT count(*) FROM agent_launches`,
	} {
		var count int

		err := inspect.QueryRowContext(t.Context(), query).Scan(&count)
		if err != nil {
			t.Errorf("%s: %v", query, err)
		}
	}
}

func TestDefaultModulesStartAndRestart(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	dir := shortfoldertest.Data(t)
	dbPath := filepath.Join(dir, "server.db")

	for range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		healthAddr, done := startServer(ctx, t, dir, defaultModules())
		assertDefaultReady(t, healthAddr)
		assertMigrated(t, dbPath)

		cancel()

		if code := <-done; code != 0 {
			t.Fatalf("server exit = %d", code)
		}
	}
}

func recordingStarts(order *[]string, failAt int) moduleSet {
	mods := defaultModules()
	mods.register = func(deps moduleDeps) (moduleHooks, error) {
		hooks, err := registerModules(deps)
		if err != nil {
			return moduleHooks{}, err
		}

		for i := range 3 {
			idx := i

			hooks.starts = append(hooks.starts, moduleStarter{
				start: func(context.Context) error {
					*order = append(*order, fmt.Sprintf("start-%d", idx))
					if idx == failAt {
						return errModuleStartFailed
					}

					return nil
				},
				stop: func(ctx context.Context) error {
					if ctx.Err() == nil {
						return errStopNotCanceled
					}

					*order = append(*order, fmt.Sprintf("stop-%d", idx))

					return nil
				},
			})
		}

		return hooks, nil
	}

	return mods
}

func TestFailedModuleStartStopsStarted(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	dir := shortfoldertest.Data(t)

	var (
		order  []string
		stderr bytes.Buffer
	)

	args := []string{"--data-dir=" + dir, testHealthFlag}
	code := run(t.Context(), newTestProcess(args, io.Discard, &stderr, "test"),
		recordingStarts(&order, 2))

	if code == 0 || !strings.Contains(stderr.String(), errModuleStartFailed.Error()) {
		t.Fatalf(
			"exit = %d, stderr = %q; want non-zero with %q",
			code, stderr.String(), errModuleStartFailed,
		)
	}

	want := []string{"start-0", "start-1", "start-2", "stop-1", "stop-0"}
	if !slices.Equal(order, want) {
		t.Fatalf("lifecycle = %v, want %v", order, want)
	}

	// The data folder lock is released so another server can start on the same folder.
	ctx, cancel := context.WithCancel(t.Context())
	healthAddr, done := startServer(ctx, t, dir, defaultModules())
	assertDefaultReady(t, healthAddr)
	cancel()

	if next := <-done; next != 0 {
		t.Fatalf("subsequent server exit = %d", next)
	}
}

func TestFailedListenerStartStopsStarted(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	busy, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || busy == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = busy.Close() })

	var (
		order  []string
		stderr bytes.Buffer
	)

	args := []string{
		"--data-dir=" + shortfoldertest.Data(t), "--health-address=" + busy.Addr().String(),
	}
	code := run(t.Context(), newTestProcess(args, io.Discard, &stderr, "test"),
		recordingStarts(&order, -1))

	if code == 0 {
		t.Fatalf("exit = 0, stderr = %q; want non-zero for busy health port", stderr.String())
	}

	want := []string{"start-0", "start-1", "start-2", "stop-2", "stop-1", "stop-0"}
	if !slices.Equal(order, want) {
		t.Fatalf("lifecycle = %v, want %v", order, want)
	}
}

func TestSystemStatusRefusedOnHealthAndLink(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	dir := shortfoldertest.Data(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	healthAddr, done := startServer(ctx, t, dir, defaultModules())

	status, body := doRequest(
		t, tcpClient(), http.MethodGet, "http://"+healthAddr+"/api/v1/system/status",
	)
	if status != http.StatusForbidden {
		t.Errorf("health listener GET /api/v1/system/status = %d %q, want 403", status, body)
	}

	// tbhb-dev/afakt#2500: on Windows, both sockets refuse every caller.
	if callerstest.Named {
		assertStatusOnSockets(t, dir)
	}

	cancel()

	if code := <-done; code != 0 {
		t.Fatalf("server exit = %d", code)
	}
}

// assertStatusOnSockets fails unless the server's own user gets its status on the API's
// socket, and no such route on the link's.
func assertStatusOnSockets(t *testing.T, dir string) {
	t.Helper()

	status, body := doRequest(
		t, unixClient(filepath.Join(dir, linkSocketFile)), http.MethodGet,
		"http://unix/api/v1/system/status",
	)
	if status != http.StatusNotFound {
		t.Errorf("link.sock GET /api/v1/system/status = %d %q, want 404", status, body)
	}

	status, body = doRequest(
		t, unixClient(filepath.Join(dir, apiSocketFile)), http.MethodGet,
		"http://unix/api/v1/system/status",
	)
	if status != http.StatusOK {
		t.Errorf("server.sock GET /api/v1/system/status = %d %q, want 200", status, body)
	}
}
