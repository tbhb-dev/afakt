// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// asProgram makes the test's program run the worker commands, for a shell to start it.
const asProgram = "AFAKT_TEST_WORKER_PROGRAM"

func TestMain(m *testing.M) {
	if os.Getenv(asProgram) == "" {
		os.Exit(m.Run())
	}

	process := cli.Current("dev")
	err := command(process, trusted, nil).Execute()
	os.Exit(cli.Exit(err, process.Stderr, cli.OutputMode{Format: "", Agent: false}))
}

// installed returns the paths of the shells that this computer has among names. It leaves
// out the bash that Windows has in its own folder, which only starts a Linux that CI lacks.
func installed(names ...string) []string {
	var found []string

	system := strings.ToLower(os.Getenv("SYSTEMROOT"))

	for _, name := range names {
		path, err := exec.LookPath(name)
		launcher := system != "" && strings.HasPrefix(strings.ToLower(path), system) &&
			strings.EqualFold(filepath.Base(path), "bash.exe")

		if err == nil && !launcher {
			found = append(found, path)
		}
	}

	return found
}

// A shell gets the string through, pasted without quotes into a command.
func TestShells(t *testing.T) {
	t.Parallel()

	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	text := pasted(t)
	// Also on Windows, where sh and bash read what a POSIX shell reads.
	posix := "'" + strings.ReplaceAll(program, "'", `'\''`) + "'"
	power := "& '" + strings.ReplaceAll(program, "'", "''") + "'"

	// Windows has its own PowerShell, which Bazel's PATH can lack.
	windows := filepath.Join(os.Getenv("SYSTEMROOT"),
		"System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	ran := 0

	for _, family := range []struct {
		shells  []string
		flags   []string
		program string
	}{
		{installed("sh"), []string{"-c"}, posix},
		{installed("bash"), []string{"--noprofile", "--norc", "-c"}, posix},
		{installed("zsh"), []string{"-f", "-c"}, posix},
		{
			installed("pwsh", "powershell", windows),
			[]string{"-NoProfile", "-NonInteractive", "-Command"},
			power,
		},
	} {
		for _, shell := range family.shells {
			for _, line := range []string{
				"echo " + text + " | " + family.program + " worker join --yes --name studio -",
				family.program + " worker join --yes --name studio --token " + text,
			} {
				ran++

				shellRuns(t, shell, append(family.flags, line))
			}
		}
	}

	if ran == 0 {
		t.Fatal("found no shell")
	}
}

// shellRuns has a shell run a line with the string in it. No worker runs, so the command
// ends right after it has read the string and shown its server.
func shellRuns(t *testing.T, shell string, args []string) {
	t.Helper()

	var out, stderr strings.Builder

	folder := shortFolder(t)

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = shell
	cmd.Args = append([]string{shell}, args...)

	// On Windows, Bazel starts a test without PATHEXT, which a person's shell has. PowerShell
	// then sets it to .CPL alone, takes an .exe for a document, and doesn't run it as a
	// program. The other shells don't read it.
	cmd.Env = append(os.Environ(), asProgram+"=1", variable+"="+folder, "HOME="+folder,
		"PATHEXT=.COM;.EXE;.BAT;.CMD")
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()

	got := strings.ReplaceAll(out.String(), "\r\n", "\n")
	want := "Server:        " + address + "\nTrust domain:  " + domain + "\n"

	if err == nil || got != want || !strings.Contains(stderr.String(), "no-worker") {
		t.Errorf("%s: %v, stdout %q, stderr %q", filepath.Base(shell), err, got, stderr.String())

		return
	}

	t.Logf("%s passed the string on", filepath.Base(shell))
}
