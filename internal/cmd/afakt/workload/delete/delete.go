// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package delete removes a local workload.
package delete

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Runner deletes a workload.
type Runner func(context.Context, factory.LocalWorkloads, string) error

// NewCmdDelete constructs the delete command.
func NewCmdDelete(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "delete ID", "Delete a workload and its data"
	cmd.Long = "Delete a local workload, its state folder and its disks. This deletes the data " +
		"in the workload, and you can't undo it. A lost workload, whose supervisor is gone, " +
		"is deleted only after a check that nothing holds its lock.\n\n" +
		"Exit status: 0 on success or help, 1 on failure."
	cmd.Example = "  afakt workload delete --local ID"
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(1))
	factory.RequireLocal(cmd)

	local := deps.LocalWorkloads
	cmd.RunE = func(command *cobra.Command, args []string) error {
		return run(command.Context(), local, args[0])
	}

	return cmd
}

// Run deletes a workload.
func Run(ctx context.Context, local factory.LocalWorkloads, id string) error {
	return errors.Join(local.Delete(ctx, id))
}
