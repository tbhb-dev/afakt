// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktwatchdog_test

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/watchdog/internal/cli/afaktwatchdog"
)

var errRun = errors.New("from the runner")

func TestRunnerGetsOptions(t *testing.T) {
	t.Parallel()

	var got []afaktwatchdog.Options

	run := func(_ context.Context, options afaktwatchdog.Options) error {
		got = append(got, options)

		return errRun
	}
	execute := func(args ...string) error {
		cmd := afaktwatchdog.NewCmdRoot(afaktwatchdog.Deps{
			Stdout: io.Discard, Stderr: io.Discard, Version: "dev", Run: run,
		})
		cmd.SetArgs(args)

		return cmd.ExecuteContext(t.Context())
	}

	for _, args := range [][]string{{}, {"--version"}, {"--service=name", "--folder=here"}} {
		_ = execute(args...)
	}

	if len(got) > 0 {
		t.Errorf("a check ran without its options: %+v", got)
	}

	for _, option := range []string{"--service=name", "--folder=here", "--address=127.0.0.1:41"} {
		err := execute("--version", option)
		if err == nil || !strings.Contains(err.Error(), "none of the others can be") {
			t.Errorf("--version with %s: %v", option, err)
		}
	}

	err := execute("--service=name", "--folder=here", "--address=127.0.0.1:41")

	want := afaktwatchdog.Options{
		Service: "name", Folder: "here", Server: netip.MustParseAddrPort("127.0.0.1:41"),
	}
	if !errors.Is(err, errRun) || len(got) != 1 || got[0] != want {
		t.Errorf("%v; got %+v, want %+v", err, got, want)
	}
}
