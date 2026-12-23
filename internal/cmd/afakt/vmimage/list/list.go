// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package list prints the VM images on this machine.
package list

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/app/vmimage"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Runner writes every image to out, and what it couldn't read to errOut.
type Runner func(ctx context.Context, images vmimage.Service, out, errOut io.Writer) error

// NewCmdList constructs the list command.
func NewCmdList(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "List the VM images"
	cmd.Example = "  afakt vmimage list"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.Flags().Bool("json", false, "Print JSON, which is the default")

	images := deps.VMImages
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		return run(command.Context(), images, command.OutOrStdout(), command.ErrOrStderr())
	}

	return cmd
}

// Run prints every image as one JSON result, and a warning for each file or
// folder that it couldn't read.
func Run(ctx context.Context, images vmimage.Service, out, errOut io.Writer) error {
	found, skipped, err := images.List(ctx)
	if err != nil {
		return errors.Join(err)
	}

	for _, problem := range skipped {
		_, err = fmt.Fprintf(errOut, "warning: %v\n", problem)
		if err != nil {
			return errors.Join(err)
		}
	}

	result := map[string]any{"schema_version": "v1", "images": found}

	return errors.Join(json.NewEncoder(out).Encode(result))
}
