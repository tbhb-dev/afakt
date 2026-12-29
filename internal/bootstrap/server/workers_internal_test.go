// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

const removedAnswer = `{"removed":true}`

// Liveness: a removal through the API ends the worker's open report at once with
// removed, and every later report of that ID gets the same.
func TestRemovedWorkerReport(t *testing.T) {
	t.Parallel()

	cfg := workerServer(t)
	stop := startListening(t, cfg, "dev")
	t.Cleanup(stop)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	report := caller(t, unixNetwork, cfg.Folders.Link)
	api := clientTransport(t, unixNetwork, cfg.Server.Socket)
	answered := make(chan string, 1)

	go func() {
		_, body := report(reportRoute, reportBody)
		answered <- strings.TrimSpace(body)
	}()

	const route = "/api/v1/workers/studio"

	// The first report has registered the worker once the API has it.
	tag := awaitTag(ctx, t, api, route)
	_, status := workerExchange(ctx, t, api, http.MethodDelete, route, tag)

	select {
	case body := <-answered:
		if status != http.StatusNoContent || body != removedAnswer {
			t.Errorf("removal %d, open report %s", status, body)
		}
	case <-time.After(5 * time.Second): // It's held for ten seconds without a removal.
		t.Fatal("the removal didn't end the open report")
	}

	checkLater(t, report)

	// Another worker takes the name, and a third one gets the hint.
	leaveOpen(t, cfg.Folders.Link, strings.Replace(reportBody, "000001", "000002", 1))

	awaitTag(ctx, t, api, route)
	checkTaken(t, report)
}

func checkLater(t *testing.T, report func(string, string) (int, string)) {
	t.Helper()

	later := strings.Replace(reportBody, `"sequence":1`, `"sequence":2`, 1)

	status, body := report(reportRoute, later)
	if status != 200 || strings.TrimSpace(body) != removedAnswer {
		t.Errorf("a later report: %d %s", status, body)
	}
}

func checkTaken(t *testing.T, report func(string, string) (int, string)) {
	t.Helper()

	third := strings.Replace(reportBody, "000001", "000003", 1)

	status, body := report(reportRoute, third)
	if status != 409 || !strings.Contains(body, "afakt worker remove NAME") {
		t.Errorf("a taken name: %d %s", status, body)
	}
}

// leaveOpen sends a report and drops its answer, which may come after the test.
func leaveOpen(t *testing.T, link, body string) {
	t.Helper()

	transport := clientTransport(t, unixNetwork, link)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://localhost/v1/worker-reports", strings.NewReader(body))
	requireOK(t, err)

	go func() {
		response, err := transport.RoundTrip(request)
		if err == nil && response != nil {
			_ = response.Body.Close()
		}
	}()
}

// awaitTag reads the worker at path until there's one, and returns its ETag.
func awaitTag(ctx context.Context, t *testing.T, api http.RoundTripper, path string) string {
	t.Helper()

	var tag string
	for tag == "" && ctx.Err() == nil {
		tag, _ = workerExchange(ctx, t, api, http.MethodGet, path, "")
	}

	return tag
}

// workerExchange sends one request to the API, and returns the ETag and the status.
func workerExchange(
	ctx context.Context, t *testing.T, api http.RoundTripper, method, path, match string,
) (string, int) {
	t.Helper()

	request, err := http.NewRequestWithContext(ctx, method, "http://localhost"+path, http.NoBody)
	if err != nil || request == nil {
		t.Fatal(err)

		return "", 0 // for nilaway, which doesn't see that Fatal ends the test
	}

	if match != "" {
		request.Header.Set("If-Match", match)
	}

	response, err := api.RoundTrip(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return "", 0
	}

	requireOK(t, response.Body.Close())

	return response.Header.Get("ETag"), response.StatusCode
}

// checkWorkerRoutes asks each route of workers about studio, which has reported to a
// server with the lock. A server without it refuses them all.
func checkWorkerRoutes(t *testing.T, socket string, sole bool) {
	t.Helper()

	const list, one = "/api/v1/workers", "/api/v1/workers/studio"

	api := clientTransport(t, unixNetwork, socket)
	expect := func(method, path, match string, status int) string {
		if !sole {
			status = http.StatusServiceUnavailable
		}

		tag, got := workerExchange(t.Context(), t, api, method, path, match)
		if got != status {
			t.Errorf("%s %s with the lock %t: %d, want %d", method, path, sole, got, status)
		}

		return tag
	}

	expect(http.MethodGet, list, "", http.StatusOK)
	tag := expect(http.MethodGet, one, "", http.StatusOK)
	expect(http.MethodDelete, one, tag, http.StatusNoContent)
}

// The same routes on a server with the built-in database, which always has its lock.
func TestWorkerRoutesWithLock(t *testing.T) {
	t.Parallel()

	cfg := workerServer(t)
	stop := startListening(t, cfg, "dev")
	t.Cleanup(stop)

	checkReport(t, cfg.Folders.Link, reportBody, 200, "{}")
	checkWorkerRoutes(t, cfg.Server.Socket, true)
}
