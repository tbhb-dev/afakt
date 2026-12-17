// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/cli"
	"go.tbhb.dev/afakt/internal/bootstrap/server"
	"go.tbhb.dev/afakt/internal/bootstrap/worker"
)

const serverService = "server"

type serviceLog struct {
	Service   string `json:"service"`
	Address   string `json:"address"`
	Source    string `json:"source"`
	Temporal  string `json:"temporal"`
	Namespace string `json:"namespace"`
	Result    string `json:"result"`
}

func checkHealth(ctx context.Context, t *testing.T, service string, logs *json.Decoder) serviceLog {
	t.Helper()

	var entry serviceLog

	for entry.Address == "" {
		err := logs.Decode(&entry)
		if err != nil {
			t.Fatal(err)
		}
	}

	if entry.Service != service || entry.Source != "--port" {
		t.Fatalf("unexpected config %v", entry)
	}

	checkEndpoint(ctx, t, entry.Address+"/healthz", "")

	if service == serverService {
		checkEndpoint(ctx, t, entry.Address+"/api/v1/version", `{"version":"v1"}`)
		checkEndpoint(ctx, t, entry.Address+"/api/v1/health", `{"status":"ok"}`)
	}

	return entry
}

func checkEndpoint(ctx context.Context, t *testing.T, endpoint, want string) {
	t.Helper()

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"http://"+endpoint,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	var client http.Client

	client.Timeout = 5 * time.Second

	resp, err := client.Do(req)
	if err != nil {
		t.Error(err)

		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: %s", endpoint, resp.Status)
	}

	if want == "" {
		return
	}

	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Fatalf("%s: content type %q", endpoint, got)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if string(body) != want {
		t.Fatalf("%s: got %s, want %s", endpoint, body, want)
	}
}

func TestServices(t *testing.T) {
	t.Parallel()

	for _, service := range []string{serverService, "worker"} {
		t.Run(service, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			logs, out := io.Pipe()
			defer func() { _ = logs.Close() }()

			done := make(chan int, 1)

			go func() {
				defer func() { _ = out.Close() }()

				args := []string{service, "--port=0", "--no-user-config"}

				empty := func(string) (string, bool) { return "", false }
				done <- cli.Run(ctx, args, io.Discard, out, empty, server.Run, worker.Run)
			}()

			checkHealth(ctx, t, service, json.NewDecoder(logs))
			cancel()

			if code := <-done; code != 0 {
				t.Fatalf("exit %d", code)
			}
		})
	}
}

func TestBinary(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot send SIGTERM")
	}

	binary := buildBinary(t)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	serverLogs, stopServer := startService(ctx, t, binary, serverService)
	defer stopServer()

	entry := checkHealth(ctx, t, serverService, serverLogs)

	workerLogs, stopWorker := startService(ctx, t, binary, "worker",
		"AFAKT_TEMPORAL_ADDRESS="+entry.Temporal,
		"AFAKT_TEMPORAL_NAMESPACE="+entry.Namespace)
	defer stopWorker()

	checkHealth(ctx, t, "worker", workerLogs)

	var completion serviceLog

	err := serverLogs.Decode(&completion)
	if err != nil {
		t.Fatal(err)
	}

	if completion.Result != "hello" {
		t.Fatalf("unexpected echo completion: %+v", completion)
	}
}

func startService(
	ctx context.Context,
	t *testing.T,
	binary, service string,
	env ...string,
) (*json.Decoder, func()) {
	t.Helper()

	cmd := exec.CommandContext(
		ctx,
		binary,
		service,
		"--port=0",
		"--no-user-config",
	) // #nosec G204 -- Test binary.

	cmd.Env = append([]string{"AFAKT_CONFIG="}, env...)

	logs, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	return json.NewDecoder(logs), func() {
		err := cmd.Process.Signal(syscall.SIGTERM)
		if err != nil {
			t.Error(err)
		}

		err = cmd.Wait()
		if err != nil {
			t.Error(err)
		}
	}
}

func buildBinary(t *testing.T) string {
	t.Helper()

	binary := os.Getenv("AFAKT_TEST_BINARY")
	if binary == "" {
		binary = filepath.Join(t.TempDir(), "afakt")

		build := exec.CommandContext(
			t.Context(),
			"go",
			"build",
			"-o",
			binary,
			".",
		) // #nosec G204 -- Output goes to the test directory.

		output, err := build.CombinedOutput()
		if err != nil {
			t.Fatalf("build: %v: %s", err, output)
		}
	}

	return binary
}

func TestServerStartRefusesWildcard(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte("[server]\npreview_address='[::]:0'"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	lookup := func(key string) (string, bool) { return path, key == "AFAKT_CONFIG" }

	var stderr strings.Builder

	code := cli.Run(
		t.Context(),
		[]string{"server", "start"},
		io.Discard,
		&stderr,
		lookup,
		server.Run,
		worker.Run,
	)
	if code != 1 || !strings.HasPrefix(stderr.String(), "error: unauthenticated-bind:") {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
}
