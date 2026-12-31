// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

func TestRun(t *testing.T) {
	t.Parallel()

	const (
		versionJSON = "{\"schema_version\":\"v1\",\"version\":\"test-build\"}\n"
		usageJSON   = "{\"code\":\"usage\",\"exit_code\":1,"
	)

	for _, test := range []struct {
		name   string
		args   []string
		env    map[string]string
		out    string
		stderr string
		status int
	}{
		{name: "version flag", args: []string{"--version"}, out: "test-build\n", env: nil, stderr: "", status: 0},
		{name: "version command", args: []string{"version", "--json"}, out: versionJSON, env: nil, stderr: "", status: 0},
		{
			name: "agent output", args: []string{"version"}, env: map[string]string{"AI_AGENT": "1"},
			out: versionJSON, stderr: "", status: 0,
		},
		{
			name: "wrong flag", args: []string{"kb", "check", "--bad", "--json"}, status: 1, env: nil, out: "",
			stderr: usageJSON + "\"hint\":\"af kb check --help\",\"message\":\"unknown flag: --bad\"," +
				"\"schema_version\":\"v1\"}\n",
		},
		{
			name: "invalid assembly", args: []string{"kb", "assemble", "--plain"}, status: 1, env: nil, out: "",
			stderr: "error: usage: give --file or --id and use nonempty values\n",
		},
		{
			name: "empty hook result", args: []string{"kb", "check", "--format", "hook"}, out: "{}\n",
			env: nil, stderr: "", status: 0,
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

func TestWorkflowsHelp(t *testing.T) {
	t.Parallel()

	const (
		group    = "workflows"
		helpFlag = "--help"
	)

	status, out, stderr := captureRun(t, helpFlag)
	if status != 0 || stderr != "" || !slices.Contains(strings.Fields(out), group) {
		t.Errorf("root help = (%d, %q, %q), want workflows listed", status, out, stderr)
	}

	status, plainHelp, stderr := captureRun(t, group)
	if status != 0 || stderr != "" || !strings.Contains(plainHelp, "af workflows") {
		t.Errorf("workflows = (%d, %q, %q), want command help", status, plainHelp, stderr)
	}

	status, out, stderr = captureRun(t, group, helpFlag)
	if status != 0 || stderr != "" || out != plainHelp {
		t.Errorf("workflows --help = (%d, %q, %q), want plain invocation help %q",
			status, out, stderr, plainHelp)
	}
}

func TestWorkflowsRejectsArguments(t *testing.T) {
	t.Parallel()

	status, out, stderr := captureRun(t, "workflows", "list")
	if status != 1 || out != "" || !strings.HasPrefix(stderr, "error: usage:") {
		t.Errorf("workflows list = (%d, %q, %q), want usage error", status, out, stderr)
	}
}

func captureRun(t *testing.T, args ...string) (int, string, string) {
	t.Helper()

	var out, stderr bytes.Buffer

	status := run(t.Context(), cli.Process{
		Args:      args,
		Stdin:     strings.NewReader(""),
		Stdout:    &out,
		Stderr:    &stderr,
		LookupEnv: func(string) (string, bool) { return "", false },
		Version:   "test-build",
	})

	return status, out.String(), stderr.String()
}
