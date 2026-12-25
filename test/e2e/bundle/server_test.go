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

	checkService(t, filepath.Join(folder, "afakt-server"))
	checkService(t, filepath.Join(folder, "afakt"), "server", "start")
	checkService(t, filepath.Join(folder, "afakt-worker"))
}

func checkService(t *testing.T, path string, args ...string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	//nolint:gosec // A program of the archive.
	service := exec.CommandContext(ctx, path, append(args, "--port=0", "--no-user-config")...)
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
