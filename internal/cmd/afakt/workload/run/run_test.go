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
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	local  = "--local"
	remove = "--rm"
	pwd    = "pwd"
)

var (
	errMissing = errors.New("fetch workload images: not found")
	errMemory  = errors.New("if nobody killed the command, the workload may have run out of memory")
)

// ended is a main process that ends with code, or afakt failing with err.
type ended struct {
	factory.LocalWorkloads //exhaustruct:optional

	code int   //exhaustruct:optional
	err  error //exhaustruct:optional
}

func (e ended) Run(
	context.Context, workload.LocalOptions, []string, bool, io.Writer, io.Writer,
) (int, error) {
	return e.code, e.err
}

func TestFlags(t *testing.T) {
	t.Parallel()

	const usage = "error: usage: give a command, and put -- before it\n"

	for _, test := range []struct {
		args       []string
		command    []string //exhaustruct:optional // What reaches the runner.
		remove     bool     //exhaustruct:optional
		code       int      //exhaustruct:optional
		diagnostic string   //exhaustruct:optional
	}{
		{args: []string{local, "--", pwd}, command: []string{pwd}},
		{args: []string{local, remove, "--", pwd}, command: []string{pwd}, remove: true},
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

			var (
				command []string
				removed bool
				errs    strings.Builder
				deps    factory.Factory
				mode    cmdutil.OutputMode
			)

			cmd := run.NewCmdRun(deps, func(
				_ context.Context, _ factory.LocalWorkloads,
				_ workload.LocalOptions, args []string, rm bool, _, _ io.Writer,
			) error {
				command, removed = args, rm

				return nil
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetArgs(test.args)

			code := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &errs, mode)
			if code != test.code || errs.String() != test.diagnostic {
				t.Fatalf("status %d, stderr %q", code, errs.String())
			}

			if !slices.Equal(command, test.command) || removed != test.remove {
				t.Fatalf("command %q, remove %t", command, removed)
			}
		})
	}
}

func TestImageFlag(t *testing.T) {
	t.Parallel()

	var (
		got  string
		errs strings.Builder
		deps factory.Factory
		mode cmdutil.OutputMode
	)

	cmd := run.NewCmdRun(deps, func(
		_ context.Context, _ factory.LocalWorkloads,
		opts workload.LocalOptions, _ []string, _ bool, _, _ io.Writer,
	) error {
		got = opts.Image

		return nil
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{local, "--image", "debian:stable", "--", "apt", "--version"})

	code := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &errs, mode)
	if code != 0 || got != "debian:stable" {
		t.Fatalf("status %d, image %q, stderr %q", code, got, errs.String())
	}

	cmd.SetArgs([]string{local, "--image", "", "--", pwd})

	code = cmdutil.Exit(cmd.ExecuteContext(t.Context()), &errs, mode)
	if code != 125 || errs.String() != "error: usage: --image needs a value\n" {
		t.Fatalf("status %d, stderr %q", code, errs.String())
	}
}

func TestExitStatus(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name       string
		main       ended
		remove     bool   //exhaustruct:optional
		code       int    //exhaustruct:optional
		diagnostic string //exhaustruct:optional
	}{
		{name: "success", main: ended{}},
		{name: "command status", main: ended{code: 7}, code: 7},
		{
			name: "killed command", main: ended{code: 137, err: errMemory}, code: 137,
			diagnostic: "error: child-exit: child exited with status 137: " + errMemory.Error() + "\n",
		},
		{
			name: "files left", main: ended{err: workload.ErrFilesLeft}, code: 125, remove: true,
			diagnostic: "error: failure: " + workload.ErrFilesLeft.Error() + "\n",
		},
		{
			name: "missing image", main: ended{err: errMissing}, code: 125,
			diagnostic: "error: failure: fetch workload images: not found\n",
		},
		{
			name: "coded error", main: ended{err: cmdutil.NewCodeError("no-room", "too little")},
			code: 125, diagnostic: "error: no-room: too little\n",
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
				opts workload.LocalOptions
			)

			err := run.Run(
				t.Context(), test.main, opts, []string{"true"}, test.remove, io.Discard, io.Discard,
			)

			code := cmdutil.Exit(err, &errs, mode)
			if code != test.code || errs.String() != test.diagnostic {
				t.Fatalf("status %d, stderr %q", code, errs.String())
			}
		})
	}
}
