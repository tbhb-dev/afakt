// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundle_test

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// The server and the worker of an unpacked release answer and stop cleanly. Services
// start them directly, and people start the server through afakt.
func TestServicesOfArchive(t *testing.T) {
	t.Parallel()

	if host == macOS {
		t.Skip("The release's server can open the person's keychain.")
	}

	folder := t.TempDir()
	archive := packHost(t, t.TempDir())
	run(t, "tar", "-xzf", archive, "-C", folder)

	checkService(t, filepath.Join(folder, "afakt-server"))
	checkService(t, filepath.Join(folder, "afakt"), "server", "start")
	checkService(t, filepath.Join(folder, "afakt-worker"))
}

func checkService(t *testing.T, path string, args ...string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	service := archived(ctx, path, append(args, "--port=0", "--no-user-config")...)
	service.Env = []string{"HOME=" + t.TempDir()}

	logs, logsErr := service.StderrPipe()

	err := errors.Join(logsErr, service.Start())
	if err != nil {
		t.Fatal(err)
	}

	entry, ended, startErr := testkit.AwaitTCP(logs)
	if startErr != nil {
		t.Fatal(errors.Join(startErr, service.Wait()))
	}

	_, readyErr := testkit.Get(ctx, entry.Address, "/readyz")
	signalErr := service.Process.Signal(syscall.SIGTERM)

	err = errors.Join(readyErr, signalErr, <-ended, service.Wait())
	if err != nil {
		t.Errorf("%s: %v", path, err)
	}
}

// archived is the command of a program that a test unpacked from an archive.
func archived(ctx context.Context, path string, args ...string) *exec.Cmd {
	//nolint:gosec // A program of the archive.
	return exec.CommandContext(ctx, path, args...)
}
