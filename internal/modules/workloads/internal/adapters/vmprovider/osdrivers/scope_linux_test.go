// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider/osdrivers"
)

// fakeSystemdRun puts a systemd-run on the PATH that ends with status.
func fakeSystemdRun(t *testing.T, status string) string {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "systemd-run")

	//nolint:gosec // A test's own program, which it has to run.
	err := os.WriteFile(path, []byte("#!/bin/sh\nexit "+status+"\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", dir)
	t.Setenv("XDG_RUNTIME_DIR", dir)

	return path
}

// Liveness: with a user manager, the program starts in a scope of its own, which
// keeps running when the kernel ends one of its processes for its memory.
func TestLeaveService(t *testing.T) {
	systemdRun := fakeSystemdRun(t, "0")
	command := exec.CommandContext(t.Context(), "/opt/afakt-workload", "--flag")

	err := osdrivers.LeaveService(t.Context(), command, "afakt-instance-one")
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		systemdRun, "--user", "--scope", "--quiet", "--collect", "--property=Delegate=yes",
		"--property=OOMPolicy=continue", "--unit=afakt-instance-one", "--",
		"/opt/afakt-workload", "--flag",
	}
	if command.Path != systemdRun || !slices.Equal(command.Args, want) {
		t.Errorf("command = %s %v", command.Path, command.Args)
	}

	if !slices.Contains(command.Env, "XDG_RUNTIME_DIR="+filepath.Dir(systemdRun)) {
		t.Error("systemd-run can't find the user manager")
	}
}

// Safety: without a user manager, the program starts as it would have.
func TestLeaveServiceWithoutUserManager(t *testing.T) {
	fakeSystemdRun(t, "1")
	command := exec.CommandContext(t.Context(), "/opt/afakt-workload")

	err := osdrivers.LeaveService(t.Context(), command, "afakt-instance-one")
	if err == nil || !strings.Contains(err.Error(), "no systemd user manager") {
		t.Fatalf("LeaveService() = %v", err)
	}

	if command.Path != "/opt/afakt-workload" || len(command.Args) != 1 || command.Env != nil {
		t.Errorf("command = %s %v", command.Path, command.Args)
	}
}
