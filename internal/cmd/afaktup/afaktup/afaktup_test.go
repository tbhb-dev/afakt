// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/afaktup"
)

func usageObject(message string) string {
	return `{"code":"usage","exit_code":1,"hint":"afaktup check --help","message":"` + message +
		`","schema_version":"v1"}` + "\n"
}

func TestMain(t *testing.T) {
	// An agent that runs this test has a variable that chooses JSON.
	t.Setenv("AFAKT_OUTPUT", "plain")

	for _, testCase := range []struct {
		args     []string
		stdout   string
		stderr   string
		exitCode int
	}{
		{[]string{"version"}, "v1.2.3\n", "", 0},
		{[]string{"--version"}, "v1.2.3\n", "", 0},
		{nil, "", "", 0},
		{[]string{"unknown"}, "", "error: usage: unknown command \"unknown\" for \"afaktup\"\n", 1},
		{strings.Fields("check --jsn"), "", "error: usage: unknown flag: --jsn\n", 1},
		{strings.Fields("check --jsn --json"), "", usageObject("unknown flag: --jsn"), 1},
		{
			strings.Fields("check --json now"), "",
			usageObject(`unknown command \"now\" for \"afaktup check\"`), 1,
		},
	} {
		var stdout, stderr strings.Builder

		var options afaktup.Options

		options.Version = "v1.2.3"

		code := afaktup.Main(t.Context(), options, testCase.args, &stdout, &stderr)
		if code != testCase.exitCode || stderr.String() != testCase.stderr {
			t.Errorf("Main(%q): exit %d, stderr %q", testCase.args, code, stderr.String())
		}

		out := stdout.String()
		if testCase.args == nil {
			if !strings.Contains(out, "Usage:") || !strings.Contains(out, "version") {
				t.Errorf("Main(%q): expected help, got %q", testCase.args, out)
			}
		} else if out != testCase.stdout {
			t.Errorf("Main(%q): stdout %q, want %q", testCase.args, out, testCase.stdout)
		}
	}
}
