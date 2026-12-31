// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package token groups the commands for worker tokens.
package token

import (
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/token/create"
	remove "go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/token/delete"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/token/list"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Options is what the worker token command group gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	// ServerFlags returns the flags that a person gave to name the server, as a shell
	// reads them and with a space before them, or nothing.
	ServerFlags func() string
}

// NewCmdToken builds the worker token command group.
func NewCmdToken(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "token", "Manage the tokens that join workers"
	cmd.Args = cli.WrapArgs(cli.CommandGroupArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return c.Help()
	}
	program := programName(opts.Process.Program)
	// A hint's command runs on this computer, so it has to reach the same server. The
	// flags are parsed when a command asks for it.
	invocation := func() string { return program + opts.ServerFlags() }
	cmd.AddCommand(
		create.NewCmdCreate(create.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output, Program: program,
			Invocation: invocation,
		}, create.Run),
		list.NewCmdList(list.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, list.Run),
		remove.NewCmdDelete(remove.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
			Invocation: invocation,
		}, remove.Run),
	)

	return cmd
}

// programName is the name that a person types to run this program, which a command
// line for them to paste starts with.
func programName(path string) string {
	name := filepath.Base(path)
	if extension := filepath.Ext(name); strings.EqualFold(extension, ".exe") {
		name = strings.TrimSuffix(name, extension)
	}

	if path == "" || shellword.Quote(name) != name {
		return "afakt"
	}

	return name
}
