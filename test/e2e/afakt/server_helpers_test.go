// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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
func serverCommand(ctx context.Context, binary, folder, port string, args ...string) *exec.Cmd {
	args = append(args, "--port="+port, "--no-user-config")
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 G702 -- Test binary.
	cmd.Env = []string{"AFAKT_STORAGE_ASSETS=" + folder, "HOME=" + folder}
	//nolint:contextcheck // The context has ended by then.
	cmd.Cancel = func() error { return killTree(cmd) }

	return cmd
}
