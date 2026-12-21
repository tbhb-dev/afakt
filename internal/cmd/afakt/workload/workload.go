// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload groups the workload commands.
package workload

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const minExecArgs = 2

var errLocal = errors.New("--local is required")

// NewCmdWorkload builds the workload command group.
func NewCmdWorkload(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "workload", "Manage workloads"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)

	create := newCommand("create", "Create a workload", cobra.NoArgs)
	create.RunE = func(command *cobra.Command, _ []string) error {
		id, err := deps.LocalWorkloads.Create(command.Context())
		if err != nil {
			return errors.Join(err)
		}

		_, err = fmt.Fprintln(command.OutOrStdout(), id)

		return errors.Join(err)
	}

	execute := newCommand(
		"exec ID -- COMMAND [ARG...]",
		"Run a command and return its exit status",
		cobra.MinimumNArgs(minExecArgs),
	)
	execute.RunE = func(command *cobra.Command, args []string) error {
		code, err := deps.LocalWorkloads.Exec(
			command.Context(), args[0], args[1:],
			command.OutOrStdout(), command.ErrOrStderr(),
		)
		if err == nil && code != 0 {
			return &cmdutil.SilentError{Err: &cmdutil.ExitError{ExitCode: code}}
		}

		return errors.Join(err)
	}

	remove := newCommand("delete ID", "Delete a workload", cobra.ExactArgs(1))
	remove.RunE = func(command *cobra.Command, args []string) error {
		return errors.Join(deps.LocalWorkloads.Delete(command.Context(), args[0]))
	}

	cmd.AddCommand(create, execute, remove)

	return cmd
}

func newCommand(use, short string, args cobra.PositionalArgs) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = use, short
	cmd.Args = cmdutil.WrapArgs(args)
	local := cmd.Flags().Bool("local", false, "Use the local macOS workload supervisor")
	cmd.PreRunE = func(command *cobra.Command, _ []string) error {
		if !*local {
			return cmdutil.FlagErrorFunc(command, errLocal)
		}

		return nil
	}

	return cmd
}
