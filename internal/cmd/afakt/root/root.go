// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the afakt command tree.
package root

import (
	"context"
	"errors"
	"slices"

	"github.com/spf13/cobra"

	configcmd "go.tbhb.dev/afakt/internal/cmd/afakt/config"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/server"
	"go.tbhb.dev/afakt/internal/cmd/afakt/version"
	"go.tbhb.dev/afakt/internal/cmd/afakt/vmimage"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/config"
)

// NewCmdRoot builds the service command tree.
func NewCmdRoot(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "afakt", "Run afakt services"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	showVersion := cmd.Flags().Bool("version", false, "Print the afakt version")
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		if *showVersion {
			return version.Run(c.OutOrStdout(), deps.Version)
		}

		return c.Help()
	}
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetOut(deps.Stdout)
	cmd.SetErr(deps.Stderr)
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)

	cmd.AddCommand(server.NewCmdServer(deps))
	cmd.AddCommand(worker.NewCmdWorker(deps))
	cmd.AddCommand(configcmd.NewCmdConfig(deps))
	cmd.AddCommand(workload.NewCmdWorkload(deps))
	cmd.AddCommand(vmimage.NewCmdVMImage(deps))
	cmd.AddCommand(version.NewCmdVersion(deps, version.Run))

	return cmd
}

var errCompletion = errors.New("shell completion is unavailable")

// Execute redacts diagnostics before reporting them, preserving usage errors and hints.
func Execute(ctx context.Context, cmd *cobra.Command, args []string) int {
	var mode cmdutil.OutputMode

	request := completionArgs(args)

	// Cobra can skip leading flags and write completion errors directly to os.Stderr.
	if len(args) > 0 && args[0] != "server" && args[0] != "worker" &&
		(slices.Contains(request, cobra.ShellCompRequestCmd) || slices.Contains(request, cobra.ShellCompNoDescRequestCmd)) {
		return cmdutil.Exit(cmdutil.FlagErrorFunc(cmd, errCompletion), cmd.ErrOrStderr(), mode)
	}

	cmd.SetArgs(append([]string{}, args...))

	err := cmd.ExecuteContext(ctx)
	if flag, ok := errors.AsType[*cmdutil.FlagError](err); ok {
		flag.Err = config.SafeFlagError(flag.Err)
	} else if err != nil {
		err = config.SafeFlagError(err)
	}

	return cmdutil.Exit(err, cmd.ErrOrStderr(), mode)
}

// Guest arguments after the separator are passed through unchanged.
func completionArgs(args []string) []string {
	if len(args) > 1 && args[0] == "workload" && (args[1] == "create" || args[1] == "exec") {
		if dash := slices.Index(args, "--"); dash >= 0 {
			return args[:dash]
		}
	}

	return args
}
