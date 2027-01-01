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

const supervisorProgram = "/opt/afakt-workload"

// leave calls LeaveService with program in the folder dir, the only one of the
// search path, in the place of systemd-run.
func leave(t *testing.T, dir, program string) (*exec.Cmd, error) {
	t.Helper()

	err := os.Symlink(program, filepath.Join(dir, "systemd-run"))
	if err != nil {
		t.Fatal(err)
	}

	command := new(exec.Cmd)
	command.Path, command.Args = supervisorProgram, []string{supervisorProgram, "--flag"}

	return command, osdrivers.LeaveService(t.Context(), command, "afakt-instance-one")
}

// Liveness: with a user manager, the program starts in a scope of its own, which
// keeps running when the kernel ends one of its processes for its memory.
func TestLeaveService(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("XDG_RUNTIME_DIR", dir)

	command, err := leave(t, dir, "/bin/true")
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"systemd-run", "--user", "--scope", "--quiet", "--collect", "--property=Delegate=yes",
		"--property=OOMPolicy=continue", "--unit=afakt-instance-one", "--",
		supervisorProgram, "--flag",
	}
	if command.Path != filepath.Join(dir, "systemd-run") || !slices.Equal(command.Args, want) {
		t.Errorf("command = %s %v", command.Path, command.Args)
	}

	if !slices.Contains(command.Env, "XDG_RUNTIME_DIR="+dir) {
		t.Error("systemd-run can't find the user manager")
	}
}

// Safety: without a user manager, the probe returns an error and the caller refuses the workload.
func TestLeaveServiceWithoutUserManager(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)

	command, err := leave(t, dir, "/bin/false")
	if err == nil || !strings.Contains(err.Error(), "no systemd user manager") {
		t.Fatalf("LeaveService() = %v", err)
	}

	if command.Path != supervisorProgram || len(command.Args) != 2 || command.Env != nil {
		t.Errorf("command = %s %v", command.Path, command.Args)
	}
}
