// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af runs the agent command line.
package af

import (
	"context"
	"io"
	"os"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Main runs af and returns its process status.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer, version string) int {
	if version == "" {
		version = "dev"
	}

	cmd, mode := root.NewCmdRoot(factory.Factory{
		Stdout:  stdout,
		Stderr:  stderr,
		Getenv:  os.Getenv,
		Version: version,
	})
	cmd.SetArgs(args)

	err := cmd.ExecuteContext(ctx)
	output, _ := mode()

	// Ctrl+C also reaches Git, which can end first and report its own failure.
	if err != nil && ctx.Err() != nil {
		err = &cmdutil.CancelError{}
	}

	return cmdutil.Exit(err, stderr, output)
}
