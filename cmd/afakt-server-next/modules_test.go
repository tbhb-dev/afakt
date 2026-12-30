// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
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

	for _, name := range []string{"database", "nats"} {
		if !ready[name] {
			t.Errorf("/readyz[%q] = false, got %v", name, ready)
		}
	}
}

func assertDefaultProject(t *testing.T, dbPath string) {
	t.Helper()

	inspect := databasetest.OpenSQL(t, "sqlite", dbPath+"?_pragma=busy_timeout(5000)")

	var (
		count           int
		projectID, name string
	)

	err := inspect.QueryRowContext(t.Context(), `SELECT count(*) FROM projects`).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf("project count = %d, want 1", count)
	}

	err = inspect.QueryRowContext(t.Context(), `SELECT id, name FROM projects`).
		Scan(&projectID, &name)
	if err != nil {
		t.Fatal(err)
	}

	if projectID != projects.DefaultID || name != "default" {
		t.Errorf(
			"project = (%q, %q), want (%q, %q)",
			projectID,
			name,
			projects.DefaultID,
			"default",
		)
	}
}

func TestDefaultModulesStartAndRestart(t *testing.T) {
	// Bazel's own temp folder can exceed Unix socket path limits on macOS.
	t.Setenv("TMPDIR", "/tmp")

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "server.db")

	for range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		healthAddr, done := startServer(ctx, t, dir, defaultModules())
		assertDefaultReady(t, healthAddr)
		assertDefaultProject(t, dbPath)

		cancel()

		if code := <-done; code != 0 {
			t.Fatalf("server exit = %d", code)
		}
	}
}
