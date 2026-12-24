// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktup runs the afaktup command line.
package afaktup

import (
	"bytes"
	"cmp"
	"context"
	"io"

	_ "embed"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/support/program"
)

//go:embed 1.root.json
var embeddedRoot []byte

// Root returns a copy of the embedded first root file of the release list.
func Root() []byte { return bytes.Clone(embeddedRoot) }

// Main runs afaktup and returns its process status.
func Main(ctx context.Context, version string, args []string, stdout, stderr io.Writer) int {
	var mode cmdutil.OutputMode

	err := program.Hold(version)
	if err != nil {
		return cmdutil.Exit(err, stderr, mode)
	}

	deps := factory.Factory{
		Stdout: stdout, Stderr: stderr, Version: cmp.Or(version, "dev"),
		Getenv: nil, Check: nil, // No command in the tree uses them yet.
	}
	cmd := root.NewCmdRoot(deps)
	cmd.SetArgs(append([]string{}, args...))

	return cmdutil.Exit(cmd.ExecuteContext(ctx), stderr, mode)
}
