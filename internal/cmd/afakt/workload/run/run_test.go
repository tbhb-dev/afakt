// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	local  = "--local"
	remove = "--rm"
	pwd    = "pwd"
)

var errMissing = errors.New("fetch workload images: not found")

// ended is a main process that ends with code, or afakt failing with err.
type ended struct {
	factory.LocalWorkloads //exhaustruct:optional

	code int   //exhaustruct:optional
	err  error //exhaustruct:optional
}

func (e ended) Run(context.Context, string, []string, bool, io.Writer, io.Writer) (int, error) {
	return e.code, e.err
}

type flagCase struct {
	args       []string
	image      string   //exhaustruct:optional
	command    []string //exhaustruct:optional // What reaches the runner.
	remove     bool     //exhaustruct:optional
	code       int      //exhaustruct:optional
	diagnostic string   //exhaustruct:optional
}

func TestFlags(t *testing.T) {
	t.Parallel()

	const usage = "error: usage: give a command, and put -- before it\n"

	for _, test := range []flagCase{
		{args: []string{local, "--", pwd}, command: []string{pwd}},
		{args: []string{local, remove, "--", pwd}, command: []string{pwd}, remove: true},
		{
			args:    []string{local, "--image", "debian:stable", "--", "apt", "--version"},
			image:   "debian:stable",
			command: []string{"apt", "--version"},
		},
		{
			args: []string{local, "--image", "", "--", pwd}, code: 125,
			diagnostic: "error: usage: --image needs a value\n",
		},
		{
			args:    []string{local, "--", "ls", remove, "--", "-a"},
			command: []string{"ls", remove, "--", "-a"},
		},
		{args: []string{local}, code: 125, diagnostic: usage},
		{args: []string{local, "--"}, code: 125, diagnostic: usage},
		{args: []string{local, "alpine"}, code: 125, diagnostic: usage},
		{args: []string{local, "alpine", "--", pwd}, code: 125, diagnostic: usage},
		{
			args: []string{"--", pwd}, code: 125,
			diagnostic: "error: usage: --local is required; server workloads are not available yet\n",
		},
		{
			args: []string{local, "--tty", "--", pwd}, code: 125,
			diagnostic: "error: usage: unknown flag: --tty\n",
		},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			t.Parallel()

			test.check(t)
		})
	}
}

func (test flagCase) check(t *testing.T) {
	t.Helper()

	var (
		image   string
		command []string
		removed bool
		errs    strings.Builder
		deps    factory.Factory
		mode    cmdutil.OutputMode
	)

	cmd := run.NewCmdRun(deps, func(
		_ context.Context, _ factory.LocalWorkloads,
		img string, args []string, rm bool, _, _ io.Writer,
	) error {
		image, command, removed = img, args, rm

		return nil
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(test.args)

	code := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &errs, mode)
	if code != test.code || errs.String() != test.diagnostic {
		t.Fatalf("status %d, stderr %q", code, errs.String())
	}

	if image != test.image || !slices.Equal(command, test.command) || removed != test.remove {
		t.Fatalf("image %q, command %q, remove %t", image, command, removed)
	}
}

func TestExitStatus(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name       string
		main       ended
		code       int    //exhaustruct:optional
		diagnostic string //exhaustruct:optional
	}{
		{name: "success", main: ended{}},
		{name: "command status", main: ended{code: 7}, code: 7},
		{name: "killed command", main: ended{code: 137}, code: 137},
		{
			name: "missing image", main: ended{err: errMissing}, code: 125,
			diagnostic: "error: failure: fetch workload images: not found\n",
		},
		{
			name: "interrupted", main: ended{err: context.Canceled}, code: 2,
			diagnostic: "error: interrupted: context canceled\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var (
				errs strings.Builder
				mode cmdutil.OutputMode
			)

			err := run.Run(
				t.Context(), test.main, "", []string{"true"}, false, io.Discard, io.Discard,
			)

			code := cmdutil.Exit(err, &errs, mode)
			if code != test.code || errs.String() != test.diagnostic {
				t.Fatalf("status %d, stderr %q", code, errs.String())
			}
		})
	}
}
