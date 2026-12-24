// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkload_test

import (
	"regexp"
	"strings"
	"testing"

	afaktworkload "go.tbhb.dev/afakt/internal/cmd/afakt-workload/afakt-workload"
)

func TestMain(t *testing.T) {
	t.Parallel()

	const failed = `^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d unknown command `

	for _, testCase := range []struct {
		args     []string
		stdout   string
		stderr   string
		exitCode int
	}{
		{[]string{"--version"}, "v1.2.3\n", `^$`, 0},
		{[]string{"--version", "extra"}, "", failed + `"--version": .+\n$`, 1},
		{[]string{"no-such-command"}, "", failed + `"no-such-command": .+\n$`, 1},
	} {
		var stdout, stderr strings.Builder

		code := afaktworkload.Main(t.Context(), "v1.2.3", testCase.args, &stdout, &stderr)
		if code != testCase.exitCode || stdout.String() != testCase.stdout {
			t.Errorf("Main(%q): exit %d, stdout %q", testCase.args, code, stdout.String())
		}

		if !regexp.MustCompile(testCase.stderr).MatchString(stderr.String()) {
			t.Errorf("Main(%q): stderr %q", testCase.args, stderr.String())
		}
	}
}
