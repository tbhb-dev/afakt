// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command af-next provides the agent command line.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, cli.Current(version))

	stop()
	os.Exit(code)
}
