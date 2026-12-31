// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The built program starts and says on its health listener that it's alive. Without a
// server it isn't ready. The check needs no server and no signal, so Windows runs it too.
func TestProgramAnswersHealth(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Unix sockets need a short path even under Bazel.

	binary, err := filepath.Abs(runfile(t, os.Getenv("AFAKT_WORKER_NEXT_TEST_BIN")))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()

	log, err := os.CreateTemp(dir, "log")
	if err != nil {
		t.Fatal(err)
	}

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = binary
	cmd.Args = []string{
		binary, "--data-dir=" + dir, "--link-socket=" + filepath.Join(dir, "link.sock"),
		testNameFlag, testHealthFlag,
	}
	cmd.Env = []string{"HOME=" + dir}
	cmd.Stdout, cmd.Stderr = log, log

	err = errors.Join(cmd.Start(), log.Close())
	if err != nil {
		t.Fatalf("start worker: %v", err)
	}

	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait() // Before the folder goes, which Windows keeps while it's open.
	})

	address := awaitLoggedAddress(t, log.Name())
	client := new(http.Client)
	client.Timeout = 5 * time.Second

	assertHealthy(t, client, address)

	checks := waitReady(t, client, address, http.StatusServiceUnavailable)
	if checks[serverLinkCheckName] {
		t.Errorf("ready without a server: %v", checks)
	}

	_, body, err := doGet(t.Context(), client, "http://"+address+"/healthz")

	want := fmt.Sprintf(`"pid":%d`, cmd.Process.Pid)
	if err != nil || !strings.Contains(body, want) {
		t.Errorf("GET /healthz = %q, %v, want %s", body, err, want)
	}
}

// awaitLoggedAddress waits until the log file says where the health listener listens.
func awaitLoggedAddress(t *testing.T, logFile string) string {
	t.Helper()

	deadline := time.Now().Add(30 * time.Second)

	for {
		data, err := os.ReadFile(filepath.Clean(logFile))
		if err != nil {
			t.Fatal(err)
		}

		// A line that the program is still writing isn't JSON yet, so it doesn't count.
		if address := healthAddressIn(bytes.NewReader(data)); address != "" {
			return address
		}

		if time.Now().After(deadline) {
			t.Fatalf("the health listener didn't start: %s", data)
		}

		time.Sleep(25 * time.Millisecond)
	}
}

// runfile returns where a file that Bazel supplies is. Windows has a manifest of them
// and no tree. testutil.Runfile does this, and should take this function's place.
func runfile(t *testing.T, name string) string {
	t.Helper()

	manifest := os.Getenv("RUNFILES_MANIFEST_FILE")
	if manifest == "" {
		return name
	}

	data, err := os.ReadFile(manifest) // #nosec G304 G703 -- Bazel supplies this path.
	if err != nil {
		t.Fatal(err)
	}

	key := os.Getenv("TEST_WORKSPACE") + "/" + filepath.ToSlash(name) + " "
	for line := range strings.Lines(string(data)) {
		if target, ok := strings.CutPrefix(strings.TrimSpace(line), key); ok {
			return filepath.FromSlash(target)
		}
	}

	t.Fatalf("missing %s in %s", name, manifest)

	return ""
}
