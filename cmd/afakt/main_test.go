// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main_test

import (
	"context"
	"errors"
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

	"go.tbhb.dev/afakt/internal/support/testkit"
)

const isWindows = runtime.GOOS == "windows"

func TestBinary(t *testing.T) {
	if isWindows {
		t.Skip("Windows cannot send SIGTERM")
	}

	// A socket's path has a limit, and Bazel's own folder is too long for it.
	t.Setenv("TMPDIR", "/tmp")

	binary := buildBinary(t)

	ctx := t.Context()

	// Only a hang takes this long. The last seconds are for the test to say so.
	if deadline, ok := t.Deadline(); ok {
		var cancel context.CancelFunc

		ctx, cancel = context.WithDeadline(ctx, deadline.Add(-5*time.Second))
		defer cancel()
	}

	stopServer := startService(ctx, t, binary, []string{"server"})
	defer stopServer()

	stopWorker := startService(ctx, t, binary, []string{"worker"})
	defer stopWorker()
}

func startService(
	ctx context.Context,
	t *testing.T,
	binary string,
	args []string,
) func() {
	t.Helper()

	args = append(args, "--port=0", "--no-user-config")
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 -- Test binary.

	cmd.Env = []string{"AFAKT_CONFIG=", "HOME=" + t.TempDir()}

	logs, err := cmd.StderrPipe()
	if err != nil {
		t.Fatalf("logs: %v", err)
	}

	err = cmd.Start()
	if err != nil {
		t.Fatalf("start: %v", err)
	}

	ended := checkHealth(ctx, t, args[0], logs)

	return func() {
		err := cmd.Process.Signal(syscall.SIGTERM)
		if err != nil {
			t.Fatalf("signal: %v", err)
		}

		err = errors.Join(<-ended, cmd.Wait())
		if err != nil {
			t.Fatalf("exit: %v", err)
		}
	}
}

func checkHealth(
	ctx context.Context,
	t *testing.T,
	service string,
	logs io.Reader,
) <-chan error {
	t.Helper()

	entry, ended, err := testkit.AwaitTCP(logs)
	if err != nil {
		t.Fatalf("%s startup: %v", service, err)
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

		return nil
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s health: %s", service, resp.Status)
	}

	return ended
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
		// With cgo, a Mac's server would open the person's keychain.
		build.Env = append(os.Environ(), "CGO_ENABLED=0")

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
