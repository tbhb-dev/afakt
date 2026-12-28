// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkload_test

import (
	"regexp"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/workload"
	afaktworkload "go.tbhb.dev/afakt/internal/cmd/afakt-workload/afakt-workload"
)

func TestMain(t *testing.T) {
	t.Parallel()

	const (
		stamp  = `^\d{4}/\d\d/\d\d \d\d:\d\d:\d\d `
		failed = stamp + `unknown command `
	)

	for _, testCase := range []struct {
		args     []string
		stdout   string
		stderr   string
		exitCode int
	}{
		{[]string{"--version"}, "v1.2.3\n", `^$`, 0},
		{[]string{"--version", "extra"}, "", failed + `"--version": .+\n$`, 1},
		{[]string{"no-such-command"}, "", failed + `"no-such-command": .+\n$`, 1},
		// A supervisor needs the program beside this test, and there is none.
		{nil, "", stamp + `afakt-workload is missing from .+\n$`, 1},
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

// A mistyped or unsupported command must not fall through to supervising.
func TestUnknownCommandListsKnown(t *testing.T) {
	t.Parallel()

	var stderr strings.Builder

	_ = afaktworkload.Main(t.Context(), "v1.2.3", []string{"no-such-command"}, &stderr, &stderr)

	for name := range workload.Commands() {
		if !strings.Contains(stderr.String(), name) {
			t.Errorf("stderr %q doesn't list %s", stderr.String(), name)
		}
	}
}

func TestDispatchesCommand(t *testing.T) {
	t.Parallel()

	if _, ok := workload.Commands()["launch-hypervisor"]; !ok {
		t.Skip("no launch-hypervisor command on this system")
	}

	var stderr strings.Builder

	args := []string{"launch-hypervisor"}

	code := afaktworkload.Main(t.Context(), "v1.2.3", args, &stderr, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "usage:") {
		t.Errorf("launch-hypervisor: exit %d, stderr %q, want its usage", code, stderr.String())
	}
}
