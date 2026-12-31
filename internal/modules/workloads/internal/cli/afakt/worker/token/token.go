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
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// Options is what the worker token command group gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// NewCmdToken builds the worker token command group.
func NewCmdToken(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "token", "Manage the tokens that join workers"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	program := programName(opts.Process.Program)
	cmd.AddCommand(
		create.NewCmdCreate(create.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output, Program: program,
		}, create.Run),
		list.NewCmdList(list.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, list.Run),
		remove.NewCmdDelete(remove.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output, Program: program,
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

	if path == "" || cli.ShellWord(name) != name {
		return "afakt"
	}

	return name
}
