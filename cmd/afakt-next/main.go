// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-next is the new afakt, which grows beside the present one until the
// switch. It asks a server on the same computer, over the server's Unix socket.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/signals"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	hangup, stopHangup, _ := signals.Driver{}.Hangup(ctx)
	code := run(hangup, cli.Current(version))

	stopHangup()
	stop()
	os.Exit(code)
}
