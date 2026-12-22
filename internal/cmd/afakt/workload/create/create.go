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

// Runner creates a workload and writes its ID.
type Runner func(context.Context, factory.LocalWorkloads, io.Writer) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create", "Create a workload"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	factory.RequireLocal(cmd)

	local := deps.LocalWorkloads
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		return run(command.Context(), local, command.OutOrStdout())
	}

	return cmd
}

// Run creates a workload and prints its ID.
func Run(ctx context.Context, local factory.LocalWorkloads, out io.Writer) error {
	id, err := local.Create(ctx)
	if err != nil {
		return errors.Join(err)
	}

	_, err = fmt.Fprintln(out, id)

	return errors.Join(err)
}
