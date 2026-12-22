// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package view prints one VM image.
package view

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/app/vmimage"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Runner writes the image that a digest names.
type Runner func(context.Context, vmimage.Service, string, io.Writer) error

// NewCmdView constructs the view command.
func NewCmdView(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "view DIGEST", "Show one VM image"
	cmd.Example = "  afakt vmimage view 0123456789ab"
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(1))
	cmd.Flags().Bool("json", false, "Print JSON, which is the default")

	images := deps.VMImages
	cmd.RunE = func(command *cobra.Command, args []string) error {
		return run(command.Context(), images, args[0], command.OutOrStdout())
	}

	return cmd
}

// Run prints the image as one JSON result.
func Run(ctx context.Context, images vmimage.Service, ref string, out io.Writer) error {
	image, err := images.View(ctx, ref)
	if err != nil {
		return errors.Join(err)
	}

	result := map[string]any{"schema_version": "v1", "image": image}

	return errors.Join(json.NewEncoder(out).Encode(result))
}
