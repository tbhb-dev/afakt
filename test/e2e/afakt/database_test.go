// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// shortFolder stands in for t.TempDir where there's a /tmp, because a socket's
// path has a limit there, and Bazel's own folder is too long for it.
func shortFolder(t *testing.T) string {
	t.Helper()

	// On Windows, /tmp has no drive, and the server needs an absolute folder.
	root, err := filepath.Abs("/tmp")
	if err != nil {
		return t.TempDir()
	}

	folder, err := os.MkdirTemp(root, "afakt") //nolint:usetesting // See above.
	if err != nil {
		return t.TempDir()
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	return folder
}

// serverCommand returns the command that starts the server with its files in folder.
// The end of ctx also ends the server that afakt runs beside itself on Windows.
func serverCommand(ctx context.Context, binary, folder string, args ...string) *exec.Cmd {
	args = append(args, "--port=0", "--no-user-config")
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 G702 -- Test binary.
	cmd.Env = []string{"AFAKT_STORAGE_ASSETS=" + folder, "HOME=" + folder}
	//nolint:contextcheck // The context has ended by then.
	cmd.Cancel = func() error { return killTree(cmd) }

	return cmd
}

// The first migration that names this deployment writes a random ID. A new database
// on the next start would give the server a different one.
func TestDefaultDatabase(t *testing.T) {
	t.Parallel()

	if isWindows || isDarwin {
		t.Skip("Linux state folder")
	}

	binary := testkit.Binary(t, os.Getenv("AFAKT_SERVER_TEST_BINARY"))
	home := shortFolder(t)
	state := filepath.Join(home, ".local", "state", "afakt")

	start := func() string {
		t.Helper()

		cmd := serverCommand(t.Context(), binary, home)
		cmd.Env = []string{"HOME=" + home}
		ready := runServer(t, cmd)

		defer func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait() // It reports the kill.
		}()

		requireOK(t, <-ready)
		refused(t, binary, home, "server-already-running", state)

		// SQLite stores the ID as text. Read it without opening another connection.
		data, err := fs.ReadFile(os.DirFS(state), "server.db")
		requireOK(t, err)

		return string(regexp.MustCompile(`deployment_[0-9a-z]{26}`).Find(data))
	}

	first := start()
	if next := start(); first == "" || next != first {
		t.Errorf("deployment %q after SIGKILL, want %q", next, first)
	}
}

// runServer starts cmd. The channel gets nil once the server listens.
func runServer(t *testing.T, cmd *exec.Cmd) <-chan error {
	t.Helper()

	logs, err := cmd.StderrPipe()
	requireOK(t, err)
	requireOK(t, cmd.Start())

	ready := make(chan error, 1)

	go func() {
		var log bytes.Buffer

		_, _, err := testkit.AwaitTCP(io.TeeReader(logs, &log))
		if err != nil {
			err = fmt.Errorf("%w: %s", err, &log)
		}

		ready <- err
	}()

	return ready
}

func refused(t *testing.T, binary, home string, reasons ...string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	cmd := serverCommand(ctx, binary, home)
	cmd.Env = []string{"HOME=" + home}

	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 1 {
		t.Fatalf("want exit 1, got %v: %s", err, output)
	}

	for _, reason := range reasons {
		if !strings.Contains(string(output), reason) {
			t.Errorf("want %q in %s", reason, output)
		}
	}
}
