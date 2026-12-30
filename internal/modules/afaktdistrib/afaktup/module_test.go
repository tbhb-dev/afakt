// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktup"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/program"
	clitest "go.tbhb.dev/afakt/internal/platform/testutil/cli"
)

const pagesDir = "../../../../docs/src/content/docs/manual/reference/commands/afaktup"

func runCLI(
	ctx context.Context,
	deps afaktup.Deps,
	args []string,
	stdout, stderr io.Writer,
) int {
	deps.Process.Args = append([]string{}, args...)
	deps.Process.Stdout = stdout
	deps.Process.Stderr = stderr
	deps.Process.LookupEnv = os.LookupEnv
	deps.Process.Version = cmp.Or(deps.Process.Version, "dev")

	var mode cli.OutputMode

	err := program.Hold(deps.Process.Version)
	if err != nil {
		return cli.Exit(err, stderr, mode)
	}

	mod, err := afaktup.New(deps)
	if err != nil {
		return cli.Exit(err, stderr, mode)
	}

	root := newRootCommand(deps.Process)
	//nolint:contextcheck // Cobra passes ExecuteContextC context into command.Context.
	mod.RegisterCLI(root)
	root.SetArgs(deps.Process.Args)

	ran, err := root.ExecuteContextC(ctx)
	if _, usage := errors.AsType[*cli.FlagError](err); usage {
		mode = cli.UsageMode(ran, err, deps.Process.Args, deps.Process.Getenv)
	}

	if err != nil && mod.Expired() {
		err = fmt.Errorf("afaktup stopped after ten minutes: %w", err)
	}

	return cli.Exit(err, stderr, mode)
}

func newRootCommand(process cli.Process) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "afaktup", "Install and update afakt"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	showVersion := cmd.Flags().Bool("version", false, "Print the afaktup version")
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if *showVersion {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), process.Version)
			if err != nil {
				return fmt.Errorf("write version: %w", err)
			}

			return nil
		}

		return cmd.Help()
	}
	cmd.SetOut(process.Stdout)
	cmd.SetErr(process.Stderr)
	cmd.SetFlagErrorFunc(cli.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)
	cmd.AddCommand(cli.NewCmdVersion(cmd.Name(), process, nil))

	return cmd
}

func usageObject(message string) string {
	return `{"code":"usage","exit_code":1,"hint":"afaktup check --help","message":"` + message +
		`","schema_version":"v1"}` + "\n"
}

func TestTreeAndPages(t *testing.T) {
	t.Parallel()

	var stdout, stderr strings.Builder

	process := cli.Process{
		Args: nil, Stdin: nil, Stdout: &stdout, Stderr: &stderr, Version: "dev",
		LookupEnv: func(string) (string, bool) { return "", false },
	}
	deps := afaktup.Deps{
		Process: process, List: "", Root: nil, Transport: nil, Verifier: nil, Limit: 0,
	}

	mod, err := afaktup.New(deps)
	if err != nil {
		t.Fatal(err)

		return
	}

	cmd := newRootCommand(process)
	mod.RegisterCLI(cmd)
	clitest.CheckTree(t, cmd)
	clitest.CheckPages(t, cmd, pagesDir)
}

func TestUsage(t *testing.T) {
	// An agent that runs this test has a variable that chooses JSON.
	t.Setenv("AFAKT_OUTPUT", "plain")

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
		{strings.Fields("check --jsn"), "", "error: usage: unknown flag: --jsn\n", 1},
		{strings.Fields("check --jsn --json"), "", usageObject("unknown flag: --jsn"), 1},
		{
			strings.Fields("check --json now"), "",
			usageObject(`unknown command \"now\" for \"afaktup check\"`), 1,
		},
	} {
		var stdout, stderr strings.Builder

		var deps afaktup.Deps

		deps.Process.Version = "v1.2.3"

		code := runCLI(t.Context(), deps, testCase.args, &stdout, &stderr)
		if code != testCase.exitCode || stderr.String() != testCase.stderr {
			t.Errorf("runCLI(%q): exit %d, stderr %q", testCase.args, code, stderr.String())
		}

		out := stdout.String()
		if testCase.args == nil {
			if !strings.Contains(out, "Usage:") || !strings.Contains(out, "version") {
				t.Errorf("runCLI(%q): expected help, got %q", testCase.args, out)
			}
		} else if out != testCase.stdout {
			t.Errorf("runCLI(%q): stdout %q, want %q", testCase.args, out, testCase.stdout)
		}
	}
}
