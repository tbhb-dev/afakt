// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

const onWindows = runtime.GOOS == "windows"

// skipWhileCallersAreRefused skips a test that needs a protected route of a server.
func skipWhileCallersAreRefused(t *testing.T) {
	t.Helper()

	if onWindows {
		t.Skip("tbhb-dev/afakt#2500: a server on Windows knows no caller yet")
	}
}

// absolute makes a path that's absolute on Linux and macOS absolute on Windows too, which
// wants a drive.
func absolute(path string) string {
	if onWindows {
		return "C:" + filepath.FromSlash(path)
	}

	return path
}

// dataFolder returns a new folder for a server's data. Call it after TMPDIR is /tmp, so
// that the sockets in it have a short path.
func dataFolder(t *testing.T) string {
	t.Helper()

	if !onWindows {
		return t.TempDir()
	}

	folder, err := testutil.ShortFolder("af")
	if err != nil {
		t.Fatal(err)
	}

	// The embedded Temporal keeps its database open until its process ends, so Windows
	// can't remove all of the folder of a server that ran in this one.
	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	return folder
}

// askToStop asks a server that runs as a process to stop, as its system does.
func askToStop(t *testing.T, cmd *exec.Cmd) {
	t.Helper()

	var err error
	if onWindows {
		err = process.Interrupt(t.Context(), cmd.Process)
	} else {
		err = cmd.Process.Signal(syscall.SIGTERM)
	}

	if err != nil {
		t.Fatal(err)
	}
}
