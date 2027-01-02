// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

func run(ctx context.Context, process cli.Process) int {
	if process.Version == "" {
		process.Version = "dev"
	}

	root := new(cobra.Command)
	root.Use = "afakt-release"
	root.Short = "Create, renew, and publish afakt's signed release list"
	root.Args = cli.WrapArgs(cobra.NoArgs)
	root.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }
	root.SilenceErrors, root.SilenceUsage = true, true
	root.Version = process.Version
	root.SetVersionTemplate("{{.Version}}\n")
	root.SetIn(process.Stdin)
	root.SetOut(process.Stdout)
	root.SetErr(process.Stderr)
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	root.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	root.SetHelpCommand(help)

	var plain cli.OutputMode

	err := registerModules(root, process)
	if err != nil {
		return cli.Exit(err, process.Stderr, plain)
	}

	root.SetArgs(process.Args)

	_, err = root.ExecuteContextC(ctx)

	return cli.Exit(err, process.Stderr, plain)
}
