// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt_test exercises the linked afakt binary.
package afakt_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/process"
)

const (
	isWindows = runtime.GOOS == "windows"
	isDarwin  = runtime.GOOS == "darwin"
)

// install copies the program at path into folder, and returns its new path.
func install(t *testing.T, folder, path, name string) string {
	t.Helper()

	target := filepath.Join(folder, name+filepath.Ext(path)) // It's .exe on Windows.

	//nolint:gosec // Bazel supplies this path, and a program has to be executable.
	content, readErr := os.ReadFile(path)
	//nolint:gosec // See above.
	err := errors.Join(readErr, os.WriteFile(target, content, 0o700))
	if err != nil {
		t.Fatal(err)
	}

	return target
}

// killTree ends afakt and its server.
func killTree(cmd *exec.Cmd) error {
	if !process.Groups() {
		// There, afakt runs the server beside itself, and it outlives afakt.
		pid := strconv.Itoa(cmd.Process.Pid)
		//nolint:gosec // The ID is a number.
		_ = exec.CommandContext(context.Background(), "taskkill", "/T", "/F", "/PID", pid).Run()
	}

	return cmd.Process.Kill() //nolint:wrapcheck // Only os/exec reads it.
}
