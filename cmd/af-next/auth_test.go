// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const authProgram = "af-next"

func TestAuthRejectsStringArgument(t *testing.T) {
	t.Parallel()

	const pasted = "afakt_af_fixture"

	var stderr bytes.Buffer

	process := cli.Process{
		Args: []string{"auth", "login", pasted}, Stdin: strings.NewReader(""),
		Stdout: io.Discard, Stderr: &stderr, Version: e2eVersion, Program: authProgram,
		LookupEnv: func(string) (string, bool) { return "", false },
	}

	status := run(t.Context(), process)
	if status != 1 || !strings.Contains(stderr.String(), "the only argument is -") {
		t.Errorf("auth login did not reject the positional argument: exit %d", status)
	}

	if strings.Contains(stderr.String(), pasted) {
		t.Error("auth login printed its argument")
	}
}

func TestAuthHelpFits60Columns(t *testing.T) {
	t.Parallel()

	const width = 60

	for _, command := range []string{"login", "status", "logout"} {
		var stdout bytes.Buffer

		process := cli.Process{
			Args: []string{"auth", command, "--help"}, Stdin: strings.NewReader(""),
			Stdout: &stdout, Stderr: io.Discard, Version: e2eVersion, Program: authProgram,
			LookupEnv: func(string) (string, bool) { return "", false },
		}

		status := run(t.Context(), process)
		if status != 0 {
			t.Errorf("%s --help exited with status %d", command, status)
		}

		for line := range strings.Lines(stdout.String()) {
			if len(strings.TrimSuffix(line, "\n")) > width {
				t.Errorf("%s --help exceeds %d columns: %q", command, width, line)
			}
		}
	}
}
