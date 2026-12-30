// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"os"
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
