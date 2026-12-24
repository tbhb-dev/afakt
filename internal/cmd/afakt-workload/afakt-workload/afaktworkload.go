// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktworkload runs the afakt-workload command line.
package afaktworkload

import (
	"context"
	"fmt"
	"io"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/workload"
	"go.tbhb.dev/afakt/internal/support/program"
)

// Main runs afakt-workload and returns its process status.
func Main(ctx context.Context, version string, args []string, stdout, stderr io.Writer) int {
	err := program.Hold(version)
	if err == nil && len(args) == 1 && args[0] == "--version" {
		_, _ = fmt.Fprintln(stdout, version)

		return 0
	}

	if err == nil {
		err = workload.Run(ctx, args)
	}

	if err != nil {
		// The line can end up in a workload's log file, so it starts with the time.
		_, _ = fmt.Fprintln(stderr, time.Now().Format("2006/01/02 15:04:05"), err)

		return 1
	}

	return 0
}
