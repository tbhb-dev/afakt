// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// executed runs cmd with args, and returns its error.
func executed(t *testing.T, cmd *cobra.Command, args ...string) error {
	t.Helper()

	var stdout strings.Builder

	cmd.SetOut(&stdout)
	cmd.SetErr(&stdout)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(append([]string{}, args...))

	err := cmd.ExecuteContext(t.Context())
	if stdout.Len() != 0 {
		t.Errorf("%q: wrote %q", args, stdout.String())
	}

	return errors.Join(err)
}

// outputFlags returns the output flags of a root command of its own.
func outputFlags() *cli.OutputFlags {
	return cli.RegisterOutputFlags(new(cobra.Command), prefix)
}

func TestNewCmdConfigShow(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{}, {"port"}} {
		var got []string

		cmd := cli.NewCmdConfigShow(environment(nil), outputFlags(), func(keys []string) error {
			got = keys

			return nil
		})

		err := executed(t, cmd, args...)
		if err != nil || got == nil || !slices.Equal(got, args) {
			t.Errorf("%q: the runner got %q, error %v", args, got, err)
		}
	}
}

func TestNewCmdConfigCheck(t *testing.T) {
	t.Parallel()

	called := false
	cmd := cli.NewCmdConfigCheck(environment(nil), outputFlags(), func() error {
		called = true

		return nil
	})

	err := executed(t, cmd)
	if err != nil || !called {
		t.Errorf("runner called: %t, error %v", called, err)
	}
}

// A wrong argument or output format is a usage error, and the runner doesn't run. An
// error of the runner has the output format of the command.
func TestConfigCommandErrors(t *testing.T) {
	t.Parallel()

	const show, check = "show", "check"

	for _, test := range []struct {
		command string
		args    []string
		format  string // Of the environment.
		usage   bool
	}{
		{show, []string{"a", "b"}, "", true},
		{check, []string{"x"}, "", true},
		{show, nil, "xml", true},
		{check, nil, "xml", true},
		{show, nil, cli.ModeJSON, false},
		{check, nil, cli.ModeJSON, false},
	} {
		ran := false
		runner := func() error {
			ran = true

			return errPlain
		}
		process := environment(map[string]string{prefix + "OUTPUT": test.format})

		cmd := cli.NewCmdConfigCheck(process, outputFlags(), runner)
		if test.command == show {
			cmd = cli.NewCmdConfigShow(process, outputFlags(), func([]string) error {
				return runner()
			})
		}

		err := executed(t, cmd, test.args...)

		_, usage := errors.AsType[*cli.FlagError](err)
		if usage != test.usage || ran == test.usage {
			t.Errorf("%s %q %q: ran %t, error %v", test.command, test.args, test.format, ran, err)
		}

		read, ok := errors.AsType[*cli.ModeError](err)
		if !test.usage && (!ok || read.Mode.Format != test.format || !errors.Is(err, errPlain)) {
			t.Errorf("%s: got %v", test.command, err)
		}
	}
}

// The group has both commands, and each says that it isn't available.
func TestNewCmdConfig(t *testing.T) {
	t.Parallel()

	for command, want := range map[string]string{
		"show":  "afakt config show isn't available yet",
		"check": "afakt config check isn't available yet",
	} {
		cmd := cli.NewCmdConfig(environment(nil), outputFlags())

		err := executed(t, cmd, command)
		if err == nil || err.Error() != want {
			t.Errorf("%s: got %v", command, err)
		}
	}
}
