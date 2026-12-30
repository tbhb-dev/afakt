// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/faults/faultsgen"
)

const usage = 2 // The exit status for arguments that don't name a tool.

// run runs the tool that the first argument names, and returns the exit status.
func run(_ context.Context, process cli.Process) int {
	if len(process.Args) > 0 {
		switch process.Args[0] {
		case "gen-faults":
			return faultsgen.Main(process.Args[1:], process.Stderr)
		case "--version":
			_, _ = fmt.Fprintln(process.Stdout, process.Version)

			return 0
		}
	}

	_, _ = fmt.Fprintln(process.Stderr, "usage: afakt-dev gen-faults FLAGS, or afakt-dev --version")

	return usage
}
