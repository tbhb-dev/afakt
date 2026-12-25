// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/afaktup"
)

func TestMain(t *testing.T) {
	t.Parallel()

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

func TestRootDigest(t *testing.T) {
	t.Parallel()

	const want = "e106a5b3f107d65c42a0e8628ef5179c91067a8c57ebeced37e9b717343f8b67"
	if sum := sha256.Sum256(afaktup.Root()); hex.EncodeToString(sum[:]) != want {
		t.Fatalf("1.root.json sha256 = %x, want %s", sum, want)
	}
}
