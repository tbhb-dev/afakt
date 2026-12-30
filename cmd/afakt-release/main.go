// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-release creates, renews, and publishes afakt's signed release list.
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
	// A reader that has gone then fails the write of the keys, so that the root
	// file is removed, and doesn't end the process.
	signal.Ignore(syscall.SIGPIPE)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, cli.Current(version))

	stop()
	os.Exit(code)
}
