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

// The server of an unpacked release answers and stops cleanly. Services start it
// directly, and people through afakt.
func TestServerOfArchive(t *testing.T) {
	t.Parallel()

	if host == macOS {
		t.Skip("The release's server can open the person's keychain.")
	}

	source, folder := t.TempDir(), t.TempDir()
	license := filepath.Join(source, "LICENSE")
	write(t, license, "license")

	for _, platform := range platforms() {
		stage(t, source, platform)
	}

	for _, name := range programs() {
		run(t, "cp", built(name), filepath.Join(source, name, name+"-"+host))
	}

	archive := filepath.Join(pack(t, source, license), "afakt-"+host+".tar.gz")
	run(t, "tar", "-xzf", archive, "-C", folder)

	checkServer(t, filepath.Join(folder, "afakt-server"))
	checkServer(t, filepath.Join(folder, "afakt"), "server", "start")
}

func checkServer(t *testing.T, path string, args ...string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	//nolint:gosec // A program of the archive.
	server := exec.CommandContext(ctx, path, append(args, "--port=0", "--no-user-config")...)
	server.Env = []string{"HOME=" + t.TempDir()}

	logs, logsErr := server.StderrPipe()

	err := errors.Join(logsErr, server.Start())
	if err != nil {
		t.Fatal(err)
	}

	entry, ended, startErr := testkit.AwaitTCP(logs)
	if startErr != nil {
		t.Fatal(errors.Join(startErr, server.Wait()))
	}

	_, readyErr := testkit.Get(ctx, entry.Address, "/readyz")
	signalErr := server.Process.Signal(syscall.SIGTERM)

	err = errors.Join(readyErr, signalErr, <-ended, server.Wait())
	if err != nil {
		t.Errorf("%s: %v", path, err)
	}
}
