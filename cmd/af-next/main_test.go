// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
	clitest "go.tbhb.dev/afakt/internal/platform/testutil/cli"
)

const (
	e2eWorkloadID = "workload_01j00000000000000000000001"
	e2eLaunchID   = "agent_launch_01kc000000e008000000000001"
	e2eVersion    = "v1.2.3"
	e2eDigest     = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	e2eImage      = "example.test/agent@" + e2eDigest
)

type runCase struct {
	name   string
	args   []string
	env    map[string]string
	out    string
	stderr string
	status int
}

func runCases() []runCase {
	const (
		versionWord = "version"
		versionJSON = "{\"schema_version\":\"v1\",\"version\":\"test-build\"}\n"
		usageJSON   = "{\"code\":\"usage\",\"exit_code\":1,"
	)

	return []runCase{
		{"version flag", []string{"--version"}, nil, "test-build\n", "", 0},
		{"version command", []string{versionWord, "--json"}, nil, versionJSON, "", 0},
		{
			"agent output",
			[]string{versionWord},
			map[string]string{"AI_AGENT": "1"},
			versionJSON, "", 0,
		},
		{
			"wrong flag",
			[]string{"kb", "check", "--bad", "--json"},
			nil, "",
			usageJSON + "\"hint\":\"af kb check --help\",\"message\":\"unknown flag: --bad\"," +
				"\"schema_version\":\"v1\"}\n", 1,
		},
		{
			"invalid assembly",
			[]string{"kb", "assemble", "--plain"},
			nil, "",
			"error: usage: give --file or --id and use nonempty values\n", 1,
		},
		{"empty hook result", []string{"kb", "check", "--format", "hook"}, nil, "{}\n", "", 0},
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	for _, test := range runCases() {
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

// Each command of the program has a name from the vocabulary of go-cli-007.
func TestCommandNames(t *testing.T) {
	t.Parallel()

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	root, flags, mode := newRoot(process)
	server := serverclient.New(process, root.PersistentFlags())

	err := registerModules(root, process, flags, mode, server)
	if err != nil {
		t.Fatal(err)
	}

	clitest.CheckTree(t, root)
}

// Inside a workload nothing names a socket, so every workload command refuses with
// socket-required before connecting anywhere. The present afakt's variables name none.
func TestWorkloadRequiresSocket(t *testing.T) {
	t.Parallel()

	present := map[string]string{"AFAKT_OUTPUT": "broken", "AFAKT_SOCKET": "/present.sock"}

	for _, env := range []map[string]string{nil, present} {
		for _, test := range []struct {
			args   string
			status int
		}{
			{"workload list", 1},
			{"workload view " + e2eWorkloadID, 1},
			{"workload logs " + e2eWorkloadID, 1},
			{"workload stop " + e2eWorkloadID, 1},
			{"workload create --image " + e2eImage, 1},
			{"workload run --image " + e2eImage + " -- echo hi", 125},
		} {
			var out, stderr strings.Builder

			status := run(t.Context(), cli.Process{
				Args: strings.Fields(test.args), Stdin: strings.NewReader(""),
				Stdout: &out, Stderr: &stderr, Version: e2eVersion,
				LookupEnv: func(key string) (string, bool) {
					value, set := env[key]

					return value, set
				},
			})
			if status != test.status || out.Len() != 0 ||
				!strings.HasPrefix(stderr.String(), "error: socket-required: ") {
				t.Errorf("%v %s: exit %d, stdout %q, stderr %q",
					env, test.args, status, &out, &stderr)
			}
		}
	}
}

// Inside a workload nothing names a socket, so agent run and agent result refuse with
// socket-required before connecting anywhere when no variable is set.
func TestAgentRequiresSocket(t *testing.T) {
	t.Parallel()

	for _, args := range []string{
		"agent run --harness claude --llm-profile claude-code:primary --image " + e2eDigest +
			" -p hello",
		"agent result " + e2eLaunchID,
	} {
		var out, stderr strings.Builder

		status := run(t.Context(), cli.Process{
			Args: strings.Fields(args), Stdin: strings.NewReader(""),
			Stdout: &out, Stderr: &stderr, Version: e2eVersion,
			LookupEnv: func(string) (string, bool) { return "", false },
		})
		if status != 1 || out.Len() != 0 ||
			!strings.HasPrefix(stderr.String(), "error: socket-required: ") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", args, status, &out, &stderr)
		}
	}
}
