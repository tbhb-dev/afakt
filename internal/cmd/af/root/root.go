// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the af command tree.
package root

import (
	"sync"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/version"
	"go.tbhb.dev/afakt/internal/cmdutil"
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
		env := make(map[string]string)
		for _, key := range []string{"AFAKT_OUTPUT", "AI_AGENT", "CLAUDECODE"} {
			env[key] = deps.Getenv(key)
		}

		return flags.Mode(env, false)
	})
	cmd.AddCommand(version.NewCmdVersion(deps, mode, version.Run))

	return cmd, mode
}
