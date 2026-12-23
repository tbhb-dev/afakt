// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

const isWindows = runtime.GOOS == "windows"

type serviceLog struct {
	Service   string `json:"service"`
	Address   string `json:"address"`
	Source    string `json:"source"`
	Temporal  string `json:"temporal"`
	Namespace string `json:"namespace"`
	Result    string `json:"result"`
}

func TestBinary(t *testing.T) {
	t.Parallel()

	if isWindows {
		t.Skip("Windows cannot send SIGTERM")
	}

	binary := buildBinary(t)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	entry, serverLogs, stopServer := startService(ctx, t, binary, []string{"server"}, nil)
	defer stopServer()

	_, _, stopWorker := startService(ctx, t, binary, []string{"worker"}, []string{
		"AFAKT_TEMPORAL_ADDRESS=" + entry.Temporal,
		"AFAKT_TEMPORAL_NAMESPACE=" + entry.Namespace,
	})
	defer stopWorker()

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
	binary string,
	args, env []string,
) (serviceLog, *json.Decoder, func()) {
	t.Helper()

	args = append(args, "--port=0", "--no-user-config")
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 -- Test binary.

	cmd.Env = append([]string{"AFAKT_CONFIG="}, env...)

	logs, err := cmd.StderrPipe()
	if err != nil {
		t.Fatalf("logs: %v", err)
	}

	err = cmd.Start()
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	decoder := json.NewDecoder(logs)
	entry := checkHealth(ctx, t, args[0], decoder)

	return entry, decoder, func() {
		err := cmd.Process.Signal(syscall.SIGTERM)
		if err != nil {
			t.Fatalf("signal: %v", err)
		}

		err = cmd.Wait()
		if err != nil {
			t.Fatalf("exit: %v", err)
		}
	}
}

func checkHealth(
	ctx context.Context,
	t *testing.T,
	service string,
	logs *json.Decoder,
) serviceLog {
	t.Helper()

	var entry serviceLog

	for entry.Address == "" {
		err := logs.Decode(&entry)
		if err != nil {
			t.Fatalf("%s startup: %v", service, err)
		}
	}

	if entry.Service != service || entry.Source != "--port" {
		t.Fatalf("unexpected config %v", entry)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"http://"+entry.Address+"/healthz",
		nil,
	)
	if err != nil {
		t.Fatalf("request: %v", err)
	}

	var client http.Client

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("health: %v", err)

		return entry
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s health: %s", service, resp.Status)
	}

	return entry
}

func buildBinary(t *testing.T) string {
	t.Helper()

	binary := os.Getenv("AFAKT_TEST_BINARY")

	// Windows Bazel tests can have a runfiles manifest without a symlink tree.
	if manifest := os.Getenv("RUNFILES_MANIFEST_FILE"); binary != "" && manifest != "" {
		return manifestBinary(t, manifest, binary)
	}

	if binary == "" {
		binary = filepath.Join(t.TempDir(), "afakt")
		if isWindows {
			binary += ".exe"
		}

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

func manifestBinary(t *testing.T, manifest, binary string) string {
	t.Helper()

	data, err := os.ReadFile(manifest) // #nosec G304 G703 -- Bazel supplies this path.
	if err != nil {
		t.Fatal(err)
	}

	key := os.Getenv("TEST_WORKSPACE") + "/" + filepath.ToSlash(binary) + " "
	for line := range strings.Lines(string(data)) {
		if target, ok := strings.CutPrefix(strings.TrimSpace(line), key); ok {
			return filepath.FromSlash(target)
		}
	}

	t.Fatalf("missing %s in %s", binary, manifest)

	return ""
}
