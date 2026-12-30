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
		{[]string{"--version"}, 0, "v1.2.3\n", ""},
		{
			[]string{"--unknown"},
			1, "",
			"error: usage: unknown flag: --unknown\n",
		},
		{
			[]string{"--service=afakt"},
			1, "",
			"error: usage: it needs --service, --address and --folder\n",
		},
	} {
		var stdout, stderr strings.Builder

		status := run(t.Context(), cli.Process{
			Args: test.args, Stdin: nil, Stdout: &stdout, Stderr: &stderr,
			LookupEnv: func(string) (string, bool) { return "", false },
			Version:   "v1.2.3",
		})
		if status != test.status || stdout.String() != test.stdout ||
			stderr.String() != test.stderr {
			t.Errorf("%q: status %d, stdout %q, stderr %q", test.args, status, &stdout, &stderr)
		}
	}
}
