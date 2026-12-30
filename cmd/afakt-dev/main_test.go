// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

func TestRun(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args           []string
		status         int
		stdout, stderr string
	}{
		{[]string{"--version"}, 0, "v1\n", ""},
		{nil, usage, "", "usage: "},
		{[]string{"--wrong"}, usage, "", "usage: "},
		{[]string{"gen-faults", "-wrong"}, usage, "", "flag provided but not defined"},
	} {
		var stdout, stderr strings.Builder

		process := cli.Process{
			Args: test.args, Stdin: nil, Stdout: &stdout, Stderr: &stderr, LookupEnv: nil,
			Version: "v1",
		}

		status := run(t.Context(), process)
		if status != test.status || stdout.String() != test.stdout ||
			!strings.HasPrefix(stderr.String(), test.stderr) {
			t.Errorf("%v: %d %q %q", test.args, status, stdout.String(), stderr.String())
		}
	}
}
