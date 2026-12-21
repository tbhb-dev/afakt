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

var errLocal = errors.New("--local is required")

// NewCmdWorkload builds the workload command group.
func NewCmdWorkload(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "workload", "Manage workloads"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)

	create := newCommand("create", "Create a workload", cobra.NoArgs)
	create.RunE = func(c *cobra.Command, _ []string) error {
		id, err := deps.LocalWorkloads.Create(c.Context())
		if err != nil {
			return err
		}

		_, err = fmt.Fprintln(c.OutOrStdout(), id)

		return errors.Join(err)
	}

	execute := newCommand(
		"exec ID -- COMMAND [ARG...]", "Run a command and return its exit status", cobra.MinimumNArgs(2),
	)
	execute.RunE = func(c *cobra.Command, args []string) error {
		code, err := deps.LocalWorkloads.Exec(
			c.Context(), args[0], args[1:], c.OutOrStdout(), c.ErrOrStderr(),
		)
		if err == nil && code != 0 {
			return &cmdutil.SilentError{Err: &cmdutil.ExitError{ExitCode: code}}
		}

		return err
	}

	remove := newCommand("delete ID", "Delete a workload", cobra.ExactArgs(1))
	remove.RunE = func(c *cobra.Command, args []string) error {
		return deps.LocalWorkloads.Delete(c.Context(), args[0])
	}

	cmd.AddCommand(create, execute, remove)

	return cmd
}

func newCommand(use, short string, args cobra.PositionalArgs) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = use, short
	cmd.Args = cmdutil.WrapArgs(args)
	local := cmd.Flags().Bool("local", false, "Use the local macOS workload supervisor")
	cmd.PreRunE = func(c *cobra.Command, _ []string) error {
		if !*local {
			return cmdutil.FlagErrorFunc(c, errLocal)
		}

		return nil
	}

	return cmd
}
