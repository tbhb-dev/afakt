// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"os"
	"strings"
	"testing"

	afaktserver "go.tbhb.dev/afakt/internal/cmd/afakt-server/afakt-server"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
)

func TestMain(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		version, arg   string
		status         int
		stdout, stderr string
	}{
		{"v1.2.3", "--version", 0, "v1.2.3\n", ""},
		{"", "--version", 0, "dev\n", ""},
		{"", "--bad", 1, "", "error: usage: unknown flag: --bad\n"},
	} {
		var stdout, stderr strings.Builder

		streams := service.Streams{Stdout: &stdout, Stderr: &stderr, LookupEnv: os.LookupEnv}

		status := afaktserver.Main(t.Context(), test.version, []string{test.arg}, streams)
		if status != test.status || stdout.String() != test.stdout ||
			stderr.String() != test.stderr {
			t.Errorf("%s: status %d, stdout %q, stderr %q", test.arg, status, &stdout, &stderr)
		}
	}
}
