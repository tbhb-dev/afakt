// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

func TestRun(t *testing.T) {
	t.Parallel()

	const versionJSON = "{\"schema_version\":\"v1\",\"version\":\"test-build\"}\n"
	const usageJSON = "{\"code\":\"usage\",\"exit_code\":1,"
	for _, test := range []struct {
		name   string
		args   []string
		env    map[string]string
		out    string
		stderr string
		status int
	}{
		{name: "version flag", args: []string{"--version"}, out: "test-build\n"},
		{name: "version command", args: []string{"version", "--json"}, out: versionJSON},
		{name: "agent output", args: []string{"version"}, env: map[string]string{"AI_AGENT": "1"}, out: versionJSON},
		{
			name: "wrong flag", args: []string{"kb", "check", "--bad", "--json"}, status: 1,
			stderr: usageJSON + "\"hint\":\"af kb check --help\",\"message\":\"unknown flag: --bad\",\"schema_version\":\"v1\"}\n",
		},
		{
			name: "invalid assembly", args: []string{"kb", "assemble", "--plain"}, status: 1,
			stderr: "error: usage: give --file or --id and use nonempty values\n",
		},
		{
			name: "empty hook result", args: []string{"kb", "check", "--format", "hook"}, out: "{}\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var out, stderr bytes.Buffer
			process := cli.Process{
				Args:   test.args,
				Stdin:  strings.NewReader(`{"cwd":"/dev/null","hook_event_name":"PostToolUse"}`),
				Stdout: &out,
				Stderr: &stderr,
				LookupEnv: func(name string) (string, bool) {
					value, ok := test.env[name]

					return value, ok
				},
				Version: "test-build",
			}

			if status := run(t.Context(), process); status != test.status ||
				out.String() != test.out || stderr.String() != test.stderr {
				t.Errorf("run = (%d, %q, %q), want (%d, %q, %q)",
					status, &out, &stderr, test.status, test.out, test.stderr)
			}
		})
	}
}
