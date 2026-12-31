// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

func TestGroups(t *testing.T) {
	t.Parallel()

	if !process.Groups() {
		t.Error("Linux can end a process group")
	}
}

// fakeSystemdRun puts a systemd-run in PATH that runs script.
func fakeSystemdRun(t *testing.T, script string) string {
	t.Helper()

	dir := t.TempDir()

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = root.Close() }()

	err = root.WriteFile("systemd-run", []byte("#!/bin/sh\n"+script+"\n"), 0o500)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", dir+":/usr/bin:/bin")

	return filepath.Join(dir, "systemd-run")
}

// The command keeps its arguments and its folder, and the scope keeps the
// workload when the kernel ends one of its processes.
func TestOwnScopeStartsTheCommandInAScope(t *testing.T) {
	// This stands in for systemd-run: it drops the options and runs the rest.
	run := fakeSystemdRun(t, `while [ "$1" != -- ]; do shift; done; shift; exec "$@"`)
	t.Setenv("XDG_RUNTIME_DIR", "")

	command := exec.CommandContext(t.Context(), "/bin/sh", "-c", `echo "$0 $XDG_RUNTIME_DIR"`, "a b")

	var out bytes.Buffer

	command.Stdout = &out

	err := process.OwnScope(t.Context(), command, "afakt-unit")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"--user", "--scope", "--property=Delegate=yes", "--property=OOMPolicy=continue",
		"--unit=afakt-unit",
	} {
		if !slices.Contains(command.Args, want) {
			t.Errorf("arguments %q lack %s", command.Args, want)
		}
	}

	err = command.Run()
	want := "a b /run/user/" + strconv.Itoa(os.Getuid()) + "\n"

	if err != nil || command.Path != run || out.String() != want {
		t.Errorf("ran %s: %q, %v, want %q", command.Path, out.String(), err, want)
	}
}

// Without a user manager, the command starts as before, and the caller learns why.
func TestOwnScopeWithoutAUserManager(t *testing.T) {
	for name, script := range map[string]string{
		"refused": `echo Failed to connect to bus >&2; exit 1`,
		"absent":  "",
	} {
		t.Run(name, func(t *testing.T) {
			if script == "" {
				t.Setenv("PATH", t.TempDir())
			} else {
				fakeSystemdRun(t, script)
			}

			command := exec.CommandContext(t.Context(), "/bin/true")
			command.Env = []string{}

			err := process.OwnScope(t.Context(), command, "afakt-unit")
			if err == nil || name == "refused" && !strings.Contains(err.Error(), "connect to bus") {
				t.Errorf("OwnScope = %v", err)
			}

			if command.Path != "/bin/true" || len(command.Env) != 0 || len(command.Args) != 1 {
				t.Errorf("command changed: %s %q %q", command.Path, command.Args, command.Env)
			}
		})
	}
}

// With the real user manager, the process keeps its ID and its inherited file, and
// runs in a unit of its own.
func TestOwnScopeWithSystemd(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = read.Close(); _ = write.Close() }()

	command := exec.CommandContext(t.Context(), "/bin/sh", "-c",
		`echo $$; cat /proc/self/cgroup >&3`)
	command.ExtraFiles = []*os.File{write}

	var out bytes.Buffer

	command.Stdout = &out
	unit := "afakt-test-" + strconv.Itoa(os.Getpid())

	err = process.OwnScope(t.Context(), command, unit)
	if err != nil {
		t.Skip("no user manager:", err)
	}

	err = command.Run()
	if err != nil {
		t.Fatal(err)
	}

	_ = write.Close()

	cgroup := new(bytes.Buffer)

	_, err = cgroup.ReadFrom(read)
	if err != nil || !strings.Contains(cgroup.String(), "/"+unit+".scope") {
		t.Errorf("cgroup = %q, %v, want the unit %s", cgroup, err, unit)
	}

	if got := strings.TrimSpace(out.String()); got != strconv.Itoa(command.Process.Pid) {
		t.Errorf("process ID = %s, want %d", got, command.Process.Pid)
	}
}
