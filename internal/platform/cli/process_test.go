// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"os"
	"runtime"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// environment returns a process that has only these variables.
func environment(variables map[string]string) cli.Process {
	var process cli.Process

	process.LookupEnv = func(name string) (string, bool) {
		value, ok := variables[name]

		return value, ok
	}

	return process
}

func TestCurrent(t *testing.T) {
	t.Setenv("AFAKT_PROCESS_TEST", "set")

	got := cli.Current("v1.2.3")

	if got.Version != "v1.2.3" || !slices.Equal(got.Args, os.Args[1:]) {
		t.Errorf("Current: version %q, arguments %q", got.Version, got.Args)
	}

	if got.Stdin != os.Stdin || got.Stdout != os.Stdout || got.Stderr != os.Stderr {
		t.Error("Current doesn't have the program's streams")
	}

	if value := got.Getenv("AFAKT_PROCESS_TEST"); value != "set" {
		t.Errorf("Getenv of a set variable = %q", value)
	}
}

func TestGetenvUnset(t *testing.T) {
	t.Parallel()

	if got := environment(nil).Getenv("HOME"); got != "" {
		t.Errorf("Getenv of an unset variable = %q", got)
	}
}

// The program of a pasted command has the call operator only where PowerShell needs it.
func TestShellProgramWithSpace(t *testing.T) {
	t.Parallel()

	want := "'/a folder/afakt-next'"
	if runtime.GOOS == "windows" {
		want = "& " + want
	}

	if got := cli.ShellProgram("/a folder/afakt-next"); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// A shell reads each word back as it was.
func TestShellWord(t *testing.T) {
	t.Parallel()

	words := map[string]string{
		"afakt-next":         "afakt-next",
		"/run/a.b/s_1.sock":  "/run/a.b/s_1.sock",
		"":                   "''",
		"/Application Sup/s": "'/Application Sup/s'",
		"it's $HOME;`x`":     "'it'\\''s $HOME;`x`'",
		"~/s":                "'~/s'",
	}
	if runtime.GOOS == "windows" {
		words["it's $HOME;`x`"] = "'it''s $HOME;`x`'"
		words[`C:\a.b\s.sock`] = `C:\a.b\s.sock`
		words["a,@b"] = "'a,@b'"
	}

	for word, want := range words {
		if got := cli.ShellWord(word); got != want {
			t.Errorf("%q: got %s, want %s", word, got, want)
		}
	}
}
