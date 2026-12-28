// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run_test

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/creack/pty"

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
	context.Context, workload.LocalRun, io.Reader, io.Writer, io.Writer,
) (int, error) {
	return e.code, e.err
}

func TestFlags(t *testing.T) { //nolint:funlen // One table of command lines.
	t.Parallel()

	const (
		usage = "error: usage: give a command after --, " +
			"or name an image with --image to run its own command\n"
		needsLocal = "error: usage: --local is required; server workloads are not available yet\n"
		image      = "--image"
		hello      = "hello-world"
		word       = "alpine"

		terminalInput = "-it"
	)

	for _, test := range []struct {
		args       []string
		command    []string //exhaustruct:optional // What reaches the runner.
		remove     bool     //exhaustruct:optional
		input      bool     //exhaustruct:optional
		code       int      //exhaustruct:optional
		diagnostic string   //exhaustruct:optional
		terminal   string   //exhaustruct:optional // What the command gets, at a terminal.
		set        string   //exhaustruct:optional // The caller's TERM.
	}{
		{args: []string{local, "--", pwd}, command: []string{pwd}},
		{
			args: []string{local, "--disk", "scratch=0B", "--", pwd}, code: 125,
			diagnostic: "error: usage: --disk scratch needs a size above zero and up to 1TiB, in B, KiB, MiB, GiB, or TiB\n",
		},
		{args: []string{local, terminalInput, "--", pwd}, command: []string{pwd}, input: true, terminal: "dumb"},
		{
			args: []string{local, "-i", "--tty", "--", pwd}, command: []string{pwd}, input: true,
			terminal: "xterm", set: "xterm",
		},
		{args: []string{local, remove, "--", pwd}, command: []string{pwd}, remove: true},
		{args: []string{local, "-i", "--", pwd}, command: []string{pwd}, input: true},
		{args: []string{local, "--interactive", "--", pwd}, command: []string{pwd}, input: true},
		{args: []string{local, "--", "ls", remove, "--", "-a"}, command: []string{"ls", remove, "--", "-a"}},
		{args: []string{local}, code: 125, diagnostic: usage},
		{args: []string{local, "--"}, code: 125, diagnostic: usage},
		{args: []string{local, word}, code: 125, diagnostic: usage},
		{args: []string{local, word, "--", pwd}, code: 125, diagnostic: usage},
		{args: []string{local, image, hello}},
		{args: []string{local, image, hello, "--"}},
		{args: []string{local, terminalInput, image, hello}, input: true, terminal: "dumb"},
		{args: []string{local, image, hello, word}, code: 125, diagnostic: usage},
		{args: []string{"--", pwd}, code: 125, diagnostic: needsLocal},
		{args: []string{image, hello}, code: 125, diagnostic: needsLocal},
		{args: []string{"--"}, code: 125, diagnostic: needsLocal},
		{args: []string{local, "-t", "--", pwd}, code: 125, diagnostic: "error: usage: -t needs -i too: give -it\n"},
		{
			args: []string{local, terminalInput, "--", pwd}, code: 125,
			diagnostic: "error: usage: -t needs a terminal on standard input: in a script, leave -t out\n",
		},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			t.Parallel()

			var (
				got   workload.LocalRun
				input io.Reader
				errs  strings.Builder
				deps  factory.Factory
				mode  cmdutil.OutputMode
			)

			deps.LookupEnv = func(string) (string, bool) { return test.set, test.set != "" }
			cmd := run.NewCmdRun(deps, func(
				_ context.Context, _ factory.LocalWorkloads,
				opts workload.LocalRun, stdin io.Reader, _, _ io.Writer,
			) error {
				got, input = opts, stdin

				return nil
			})
			cmd.SilenceErrors, cmd.SilenceUsage = true, true
			cmd.SetIn(strings.NewReader("hi"))
			cmd.SetArgs(test.args)

			if test.terminal != "" {
				cmd.SetIn(openTerminal(t))
			}

			code := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &errs, mode)
			if code != test.code || errs.String() != test.diagnostic ||
				!slices.Equal(got.Command, test.command) || got.Remove != test.remove ||
				got.Streams != (workload.Streams{Input: test.input, Terminal: test.terminal}) ||
				(input != nil) != test.input {
				t.Fatalf("status %d, stderr %q, opts %+v, stdin %t",
					code, errs.String(), got, input != nil)
			}
		})
	}
}

func openTerminal(t *testing.T) *os.File {
	t.Helper()

	_, terminal, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip(err)
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = terminal.Close() })

	return terminal
}

func TestImageAndDiskFlags(t *testing.T) {
	t.Parallel()

	var (
		got  workload.LocalOptions
		errs strings.Builder
		deps factory.Factory
		mode cmdutil.OutputMode
	)

	cmd := run.NewCmdRun(deps, func(
		_ context.Context, _ factory.LocalWorkloads,
		opts workload.LocalRun, _ io.Reader, _, _ io.Writer,
	) error {
		got = opts.Options

		return nil
	})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{local, "--image", "debian:stable", "--disk", "scratch=3GiB"})

	want := workload.DiskSizes{Workspace: 32 << 30, Scratch: 4 << 30}

	code := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &errs, mode)
	if code != 0 || got.Image != "debian:stable" || got.Disks != want {
		t.Fatalf("status %d, options %+v, stderr %q", code, got, errs.String())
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
				opts workload.LocalRun
			)

			opts.Command, opts.Remove = []string{"true"}, test.remove
			err := run.Run(t.Context(), test.main, opts, nil, io.Discard, io.Discard)

			code := cmdutil.Exit(err, &errs, mode)
			if code != test.code || errs.String() != test.diagnostic {
				t.Fatalf("status %d, stderr %q", code, errs.String())
			}
		})
	}
}
