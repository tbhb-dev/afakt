// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create launches a local workload.
package create

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

var errSeparator = errors.New("put -- before the command")

// Runner creates a workload and writes its ID.
type Runner func(context.Context, factory.LocalWorkloads, []string, io.Writer) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create [-- COMMAND [ARG...]]", "Create a workload"
	cmd.Long = "Create a local workload and print its ID. A command after -- is its main process, " +
		"and the workload takes no more commands once that ends. Without one, it runs until deleted."
	cmd.Example = "  afakt workload create --local\n  afakt workload create --local -- make test"
	// The separator keeps a mistyped argument from running as a command.
	cmd.Args = cmdutil.WrapArgs(func(command *cobra.Command, args []string) error {
		if len(args) > 0 && command.ArgsLenAtDash() != 0 {
			return errSeparator
		}

		return nil
	})
	factory.RequireLocal(cmd)

	local := deps.LocalWorkloads
	cmd.RunE = func(command *cobra.Command, args []string) error {
		return run(command.Context(), local, args, command.OutOrStdout())
	}

	return cmd
}

// Run creates a workload and prints its ID.
func Run(
	ctx context.Context, local factory.LocalWorkloads, command []string, out io.Writer,
) error {
	id, err := local.Create(ctx, command)
	if err != nil {
		return errors.Join(err)
	}

	_, err = fmt.Fprintln(out, id)

	return errors.Join(err)
}
