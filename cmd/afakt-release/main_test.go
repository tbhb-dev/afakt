// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

func TestMain(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args     []string
		code     int
		out, say string
	}{
		{[]string{"--version"}, 0, "v1.2.3\n", ""},
		{[]string{"list", "--help"}, 0, "Publish and renew the signed release list", ""},
		{[]string{"root", "--help"}, 0, "Create and renew the release list root metadata", ""},
		{[]string{"--unknown"}, 1, "", "error: usage: unknown flag: --unknown"},
	} {
		var stdout, stderr bytes.Buffer

		process := cli.Process{
			Args:      test.args,
			Stdin:     nil,
			Stdout:    &stdout,
			Stderr:    &stderr,
			LookupEnv: func(string) (string, bool) { return "", false },
			Version:   "v1.2.3",
		}

		code := run(t.Context(), process)
		if code != test.code || !strings.Contains(stdout.String(), test.out) ||
			!strings.Contains(stderr.String(), test.say) ||
			(test.say == "") != (stderr.Len() == 0) {
			t.Errorf("run(%v): exit %d, %q, %q; want %d, %q, %q",
				test.args, code, stdout.String(), stderr.String(), test.code, test.out, test.say)
		}
	}
}
