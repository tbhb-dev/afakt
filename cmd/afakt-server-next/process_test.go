// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	systemapi "go.tbhb.dev/afakt/sdk/go/system"
)

const (
	testAPI = "http://unix"
	// Far more than a start or a stop takes, for a busy machine.
	processLimit = 60 * time.Second
)

// The built program answers on its socket, stops with status 0, and starts again on the
// same folder.
func TestProgramStartsStopsAndStartsAgain(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Unix sockets need a short path even under Bazel.

	binary, err := filepath.Abs(os.Getenv("AFAKT_SERVER_NEXT_TEST_BIN"))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()

	for _, logName := range []string{"first.log", "restart.log"} {
		stop := startProcess(t, dir, binary, logName, os.DevNull)
		assertPrivatePaths(
			t, dir, filepath.Join(dir, apiSocketFile), filepath.Join(dir, linkSocketFile),
		)
		stop()
	}

	for _, name := range []string{"server.db", filepath.Join(temporalDirName, "builtin-temporal.db")} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Size() == 0 {
			t.Errorf("stat %s: %v, %v", name, info, err)
		}
	}
}

// The built program starts and says on its health listener that it's alive and ready.
// The check needs no socket that knows its caller and no signal, so Windows runs it too.
func TestProgramAnswersHealth(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Unix sockets need a short path even under Bazel.

	binary, err := filepath.Abs(runfile(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BIN")))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	cmd := runProgram(t, dir, binary, "health.log", os.DevNull)
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait() // Before the folder goes, which Windows keeps while it's open.
	})

	address := awaitLogAddress(t, filepath.Join(dir, "health.log"), healthLogAddress)
	assertDefaultReady(t, address)

	_, body := doRequest(t, tcpClient(), http.MethodGet, "http://"+address+"/healthz")
	if want := fmt.Sprintf(`"pid":%d`, cmd.Process.Pid); !strings.Contains(body, want) {
		t.Errorf("GET /healthz = %q, want %s", body, want)
	}
}

// runProgram runs the program on dir with the configuration file configFile, and with its
// output in the file logName of dir.
func runProgram(t *testing.T, dir, binary, logName, configFile string) *exec.Cmd {
	t.Helper()

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	log, err := root.Create(logName)
	if err != nil {
		t.Fatal(errors.Join(err, root.Close()))
	}

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = binary
	cmd.Args = []string{binary, "--data-dir=" + dir, testHealthFlag}
	cmd.Env = []string{"HOME=" + dir, configEnv + "=" + configFile}
	cmd.Stdout, cmd.Stderr = log, log

	err = errors.Join(cmd.Start(), log.Close(), root.Close())
	if err != nil {
		t.Fatalf("start server: %v", err)
	}

	return cmd
}

// startProcess starts the program on dir, waits until it's ready, and returns what stops it.
func startProcess(t *testing.T, dir, binary, logName, configFile string) func() {
	t.Helper()

	cmd := runProgram(t, dir, binary, logName, configFile)
	finished := make(chan struct{})

	var exitErr error

	go func() {
		exitErr = cmd.Wait()

		close(finished)
	}()

	t.Cleanup(func() {
		select {
		case <-finished:
		default:
			_ = cmd.Process.Kill()

			<-finished
		}
	})

	// A new client for each process, so that no connection to the one before is left.
	transport := unixClient(filepath.Join(dir, apiSocketFile))
	awaitProcess(t, transport, cmd.Process.Pid, finished)

	return func() {
		t.Helper()
		transport.CloseIdleConnections()

		err := cmd.Process.Signal(syscall.SIGTERM)
		if err != nil {
			t.Fatal(err)
		}

		select {
		case <-finished:
			if exitErr != nil {
				t.Fatalf("server exit: %v", exitErr)
			}
		case <-time.After(processLimit):
			t.Fatalf("server failed to stop within %v", processLimit)
		}
	}
}

// awaitProcess waits until the server says on its socket that it's healthy, and then
// checks its status.
func awaitProcess(
	t *testing.T, transport systemapi.HttpRequestDoer, pid int, finished <-chan struct{},
) {
	t.Helper()

	system, err := systemapi.NewClientWithResponses(testAPI, systemapi.WithHTTPClient(transport))
	if err != nil || system == nil {
		t.Fatal(err)

		return
	}

	ctx, cancel := context.WithTimeout(t.Context(), processLimit)
	defer cancel()

	awaitHealthy(ctx, t, system, finished)

	status, err := system.GetStatusWithResponse(ctx)
	if err != nil || status == nil || status.JSON200 == nil {
		t.Fatalf("read server status: %v", err)

		return
	}

	if status.JSON200.Pid != pid || status.JSON200.Requests != 0 || status.JSON200.Version == "" {
		t.Fatalf("server status = %+v, want pid %d and no running requests", status.JSON200, pid)
	}
}

// awaitHealthy waits until the server says that it's healthy.
func awaitHealthy(
	ctx context.Context,
	t *testing.T,
	system *systemapi.ClientWithResponses,
	finished <-chan struct{},
) {
	t.Helper()

	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()

	for {
		health, _ := system.GetHealthWithResponse(ctx) // The socket may not be listening yet.
		if health != nil && health.JSON200 != nil &&
			health.JSON200.Status == systemapi.HealthStatusOk {
			return
		}

		select {
		case <-ticker.C:
		case <-finished:
			t.Fatal("server exited before readiness")
		case <-ctx.Done():
			t.Fatal("server failed to become ready")
		}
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
