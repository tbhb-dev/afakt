// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package exec_test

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
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/exec"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	localFlag = "--local"
	demoID    = "demo"
	trueCmd   = "true"
)

var errMemory = errors.New(
	"if nobody killed the command, the workload may have run out of memory; " +
		"run 'afakt workload exec --local demo -- dmesg' to check",
)

type killed struct {
	factory.LocalWorkloads //exhaustruct:optional

	reason error
}

func (k killed) Exec(
	context.Context, string, []string, io.Reader, io.Writer, io.Writer,
) (int, error) {
	return 137, k.reason
}

func TestExitStatus(t *testing.T) {
	t.Parallel()

	var (
		stderr strings.Builder
		mode   cmdutil.OutputMode
	)

	err := exec.Run(
		t.Context(),
		killed{reason: errMemory},
		exec.Options{ID: demoID, Args: []string{trueCmd}},
		nil,
		io.Discard,
		io.Discard,
	)
	status := cmdutil.Exit(err, &stderr, mode)

	if status != 137 ||
		stderr.String() != "error: child-exit: child exited with status 137: "+errMemory.Error()+"\n" {
		t.Fatalf("status %d, stderr %q", status, &stderr)
	}
}

type standIn struct {
	factory.LocalWorkloads //exhaustruct:optional

	calls         int      //exhaustruct:optional
	execCalls     int      //exhaustruct:optional
	terminalCalls int      //exhaustruct:optional
	id            string   //exhaustruct:optional
	term          string   //exhaustruct:optional
	args          []string //exhaustruct:optional
	stdin         *os.File //exhaustruct:optional
	code          int      //exhaustruct:optional
}

func (s *standIn) Exec(
	_ context.Context, id string, args []string, _ io.Reader, _, _ io.Writer,
) (int, error) {
	s.calls++
	s.execCalls++
	s.id, s.args = id, args

	return s.code, nil
}

func (s *standIn) Terminal(
	_ context.Context, id, terminalType string, args []string, stdin *os.File, _, _ io.Writer,
) (int, error) {
	s.calls++
	s.terminalCalls++
	s.id, s.term, s.args, s.stdin = id, terminalType, args, stdin

	return s.code, nil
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

type terminalFlagCase struct {
	name       string
	args       []string
	termEnv    string   //exhaustruct:optional
	usePTY     bool     //exhaustruct:optional
	code       int      //exhaustruct:optional
	diagnostic string   //exhaustruct:optional
	wantCalls  int      //exhaustruct:optional
	wantTerm   string   //exhaustruct:optional
	wantArgs   []string //exhaustruct:optional
}

func (test terminalFlagCase) check(t *testing.T) {
	t.Helper()

	var (
		errs  strings.Builder
		mode  cmdutil.OutputMode
		local = &standIn{code: test.code}
		deps  factory.Factory
		ptyIn *os.File
	)

	deps.LocalWorkloads = local
	deps.LookupEnv = func(string) (string, bool) {
		return test.termEnv, test.termEnv != ""
	}

	cmd := exec.NewCmdExec(deps, exec.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetIn(strings.NewReader("hi"))
	cmd.SetArgs(test.args)

	if test.usePTY {
		ptyIn = openTerminal(t)
		cmd.SetIn(ptyIn)
	}

	code := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &errs, mode)
	if code != test.code || errs.String() != test.diagnostic ||
		local.calls != test.wantCalls || local.terminalCalls != test.wantCalls ||
		local.execCalls != 0 || local.term != test.wantTerm ||
		!slices.Equal(local.args, test.wantArgs) || local.stdin != ptyIn {
		t.Fatalf("status %d, stderr %q, local %+v", code, errs.String(), local)
	}
}

func TestExecTerminalFlags(t *testing.T) {
	t.Parallel()

	for _, test := range []terminalFlagCase{
		{
			name:       "t without i",
			args:       []string{localFlag, "-t", demoID, "--", trueCmd},
			code:       1,
			diagnostic: "error: usage: -t needs -i too: give -it\n",
		},
		{
			name:       "it without terminal",
			args:       []string{localFlag, "-it", demoID, "--", trueCmd},
			code:       1,
			diagnostic: "error: usage: -t needs a terminal on standard input: in a script, leave -t out\n",
		},
		{
			name:      "it with pty and empty TERM",
			args:      []string{localFlag, "-it", demoID, "--", "vi", "README.md"},
			usePTY:    true,
			code:      7,
			wantCalls: 1,
			wantTerm:  "dumb",
			wantArgs:  []string{"vi", "README.md"},
		},
		{
			name:      "i and tty with pty",
			args:      []string{localFlag, "-i", "--tty", demoID, "--", "echo", "-n", "a b"},
			termEnv:   "xterm-256color",
			usePTY:    true,
			wantCalls: 1,
			wantTerm:  "xterm-256color",
			wantArgs:  []string{"echo", "-n", "a b"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			test.check(t)
		})
	}
}
