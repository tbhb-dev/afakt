// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

var _ error = (*exec.ExitError)(nil) // errors.AsType matches the pointer.

// signalDelay bounds the wait for the signal that killed Git to reach af.
const signalDelay = time.Second

func run(ctx context.Context, process cli.Process) int {
	if process.Version == "" {
		process.Version = "dev"
	}

	root := new(cobra.Command)
	// Keep the af command path in help and diagnostics during the port.
	root.Use = "af"
	root.Short = "Use afakt as an agent"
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

	flags := cli.RegisterOutputFlags(root, "AFAKT_")
	mode := sync.OnceValues(func() (cli.OutputMode, error) {
		return flags.Mode(process.Getenv, false)
	})

	var output cli.OutputMode

	err := registerModules(root, process, mode)
	if err != nil {
		return cli.Exit(err, process.Stderr, output)
	}

	root.AddCommand(cli.NewCmdVersion(root.Name(), process, mode))
	root.SetArgs(process.Args)

	ran, err := root.ExecuteContextC(ctx)
	if _, usage := errors.AsType[*cli.FlagError](err); usage {
		output = flags.UsageMode(ran, err, process.Args, process.Getenv)
	} else {
		output, _ = mode()
	}

	if err != nil && interrupted(ctx, err) {
		err = new(cli.CancelError)
	}

	return cli.Exit(err, process.Stderr, output)
}

// Ctrl+C also reaches Git, which can end before the signal cancels the context.
func interrupted(ctx context.Context, err error) bool {
	child, ok := errors.AsType[*exec.ExitError](err)
	if ok && child.ExitCode() == -1 {
		select {
		case <-ctx.Done():
		case <-time.After(signalDelay):
		}
	}

	return ctx.Err() != nil
}
