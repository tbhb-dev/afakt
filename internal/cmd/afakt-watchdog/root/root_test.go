// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
	"go.tbhb.dev/afakt/internal/cmd/afakt-watchdog/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt-watchdog/root"
)

var errRun = errors.New("from the runner")

func TestRunnerGetsOptions(t *testing.T) {
	t.Parallel()

	var got []watchdog.Options

	run := func(_ context.Context, options watchdog.Options) error {
		got = append(got, options)

		return errRun
	}
	execute := func(args ...string) error {
		cmd := root.NewCmdRoot(
			factory.Factory{Stdout: io.Discard, Stderr: io.Discard, Version: "dev"}, run,
		)
		cmd.SetArgs(args)

		return cmd.ExecuteContext(t.Context())
	}

	for _, args := range [][]string{nil, {"--version"}, {"--service=name", "--folder=here"}} {
		_ = execute(args...)
	}

	if len(got) > 0 {
		t.Errorf("a check ran without its options: %+v", got)
	}

	err := execute("--service=name", "--folder=here", "--address=127.0.0.1:41")

	want := watchdog.Options{
		Service: "name", Folder: "here", Server: netip.MustParseAddrPort("127.0.0.1:41"),
	}
	if !errors.Is(err, errRun) || len(got) != 1 || got[0] != want {
		t.Errorf("%v; got %+v, want %+v", err, got, want)
	}
}
