// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af runs the agent command line.
package af

import (
	"io"
	"os"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Main runs af and returns its process status.
func Main(args []string, stdout, stderr io.Writer, version string) int {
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

	err := cmd.Execute()
	output, _ := mode()

	return cmdutil.Exit(err, stderr, output)
}
