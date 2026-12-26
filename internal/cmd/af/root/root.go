// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the af command tree.
package root

import (
	"sync"

	"github.com/spf13/cobra"

	bootkb "go.tbhb.dev/afakt/internal/bootstrap/kb"
	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/kb"
	"go.tbhb.dev/afakt/internal/cmd/af/pr"
	"go.tbhb.dev/afakt/internal/cmd/af/version"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

// NewCmdRoot shares one output selection between the runner and diagnostics.
func NewCmdRoot(deps factory.Factory) (*cobra.Command, func() (cmdutil.OutputMode, error)) {
	cmd := new(cobra.Command)
	cmd.Use = "af"
	cmd.Short = "Use afakt as an agent"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.Version = deps.Version
	cmd.SetVersionTemplate("{{.Version}}\n")
	cmd.SetOut(deps.Stdout)
	cmd.SetErr(deps.Stderr)
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)

	flags := cmdutil.RegisterOutputFlags(cmd)
	mode := sync.OnceValues(func() (cmdutil.OutputMode, error) {
		return flags.Mode(deps.Getenv, false)
	})

	set, err := kblint.NewSet(rules.All()...)
	if err != nil {
		panic(err) // The built-in rule descriptors must be valid.
	}

	reader := bootkb.New()
	cmd.AddCommand(
		kb.NewCmdKB(deps, mode, reader.Load, reader.Changed, set, reader.Query, reader.Assemble),
		pr.NewCmdPR(deps, mode),
		version.NewCmdVersion(deps, mode, version.Run),
	)

	return cmd, mode
}
