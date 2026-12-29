// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
	"go.tbhb.dev/afakt/internal/config"
)

const workersRoute = "GET /api/v1/workers"

// startListening runs a server with this version until the function that it returns
// stops it. It returns once the server listens.
func startListening(t *testing.T, cfg config.Config, version string) func() {
	t.Helper()

	cfg.Version = version
	ctx, stop := context.WithCancel(t.Context())
	reader, writer := io.Pipe()
	done := make(chan error, 1)

	go func() {
		done <- Run("")(ctx, slog.New(slog.NewTextHandler(writer, nil)), cfg)

		_ = writer.Close()
	}()

	var logged strings.Builder

	for lines := bufio.NewScanner(reader); !strings.Contains(logged.String(), "msg=listening"); {
		if !lines.Scan() {
			t.Fatalf("Run() = %v, log %s", <-done, &logged)
		}

		logged.WriteString(lines.Text() + "\n")
	}

	go func() { _, _ = io.Copy(io.Discard, reader) }()

	return func() {
		stop()
		requireOK(t, <-done)
	}
}

// readiness asks the server on socket for its one worker, and returns its condition.
func readiness(t *testing.T, socket string) string {
	t.Helper()

	status, body := caller(t, unixNetwork, socket)(workersRoute, "")

	// The composition root doesn't use the API's types.
	var list struct {
		Workers []struct {
			Status struct {
				Conditions []struct {
					Status string `json:"status"`
					Reason string `json:"reason"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"workers"`
	}

	requireOK(t, json.Unmarshal([]byte(body), &list))

	if status != 200 || len(list.Workers) != 1 {
		t.Fatalf("list: %d %s", status, body)

		return "" // for nilaway, which doesn't see that Fatal ends the test
	}

	ready := list.Workers[0].Status.Conditions[0]

	return strings.TrimSpace(ready.Status + " " + ready.Reason)
}

// Safety and liveness: after a restart, an update and a rollback of the server, each
// before the next report, a worker of another version isn't ready, and the worker's own
// reason comes back once the versions match again. It runs on both databases.
func TestWorkersAfterRestartAndUpdate(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	t.Run("sqlite", func(t *testing.T) {
		cfg := workerServer(t)
		path := filepath.Join(cfg.Folders.Store, "server.db")
		checkVersions(t, cfg, "sqlite", path)
	})

	// CI runs this binary with the database. Without it, only SQLite runs.
	if database := os.Getenv("AFAKT_TEST_SERVER_POSTGRES"); database != "" {
		t.Run("postgres", func(t *testing.T) {
			cfg := workerServer(t)
			cfg.PostgresURL = database
			checkVersions(t, cfg, "pgx", database)
		})
	}
}

// workerServer is the configuration of a server with the API's socket and link.sock.
func workerServer(t *testing.T) config.Config {
	t.Helper()

	folder := socketFolder(t)
	cfg := listenerConfig("127.0.0.1", filepath.Join(folder, "api.sock"))
	cfg.Folders.Store = stateFolder(t)
	cfg.Folders.Link = filepath.Join(folder, "link.sock")
	cfg.Folders.Runtime = folder

	return cfg
}

func checkVersions(t *testing.T, cfg config.Config, driver, path string) {
	t.Helper()

	const reason = "TakesNoLaunchesYet"

	report := strings.NewReplacer(`"version":"dev"`, `"version":"v1"`,
		`"status":"true","reason":""`, `"status":"false","reason":"`+reason+`"`).Replace(reportBody)

	stop := startListening(t, cfg, "v1")
	database := storetest.OpenSQL(t, driver, path)
	// Another test can have left a worker in the database that they share.
	empty := func() {
		_, err := database.ExecContext(context.WithoutCancel(t.Context()), "DELETE FROM workers")
		requireOK(t, err)
	}

	empty()
	t.Cleanup(empty)
	checkReport(t, cfg.Folders.Link, report, 200, "{}")

	if got := readiness(t, cfg.Server.Socket); got != "false "+reason {
		t.Errorf("after the report: %s", got)
	}

	for _, step := range []struct{ version, want string }{
		{"v1", "false " + reason},       // A restart.
		{"v2", "false VersionMismatch"}, // An update.
		{"v1", "false " + reason},       // A rollback.
	} {
		stop()

		stop = startListening(t, cfg, step.version)

		if got := readiness(t, cfg.Server.Socket); got != step.want {
			t.Errorf("a server with %s: %s, want %s", step.version, got, step.want)
		}
	}

	// No start and no read wrote to the row.
	const stored = `SELECT 1 FROM workers WHERE version='v1' AND revision=1 AND
		worker_not_ready_reason='` + reason + `' AND report_run=3 AND report_sequence=1`
	requireOK(t, database.QueryRowContext(t.Context(), stored).Scan(new(int)))

	stop()
}
