// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworkload runs the afakt-workload command line.
package afaktworkload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/workload"
	"go.tbhb.dev/afakt/internal/support/program"
)

var errCommand = errors.New("unknown command")

// Main runs afakt-workload and returns its process status.
func Main(ctx context.Context, version string, args []string, stdout, stderr io.Writer) int {
	err := program.Hold(version)
	if err == nil && len(args) == 1 && args[0] == "--version" {
		_, _ = fmt.Fprintln(stdout, version)

		return 0
	}

	if err == nil {
		err = run(ctx, args)
	}

	if err != nil {
		// The line can end up in a workload's log file, so it starts with the time.
		_, _ = fmt.Fprintln(stderr, time.Now().Format("2006/01/02 15:04:05"), err)
	}

	return workload.Status(err)
}

// run runs the command that args start with, or else supervises one workload.
func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		//nolint:contextcheck,wrapcheck // A supervisor outlasts whoever starts it. Its error is complete.
		return workload.Run()
	}

	commands := workload.Commands()

	command, ok := commands[args[0]]
	if !ok {
		known := "this operating system has no commands"
		if len(commands) > 0 {
			known = "the commands are " + strings.Join(slices.Sorted(maps.Keys(commands)), ", ")
		}

		return fmt.Errorf("%w %q: %s", errCommand, args[0], known)
	}

	return command(ctx, args[1:])
}
