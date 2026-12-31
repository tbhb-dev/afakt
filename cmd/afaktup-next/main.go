// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afaktup-next installs and updates afakt using the RFC 0018 module layout.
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
	run := prepareRun(cli.Current(version))
	code := run(ctx)

	stop()
	os.Exit(code)
}
