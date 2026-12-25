// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afaktup installs and updates afakt for the current user.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"go.tbhb.dev/afakt/internal/cmd/afaktup/afaktup"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	var options afaktup.Options

	options.Version = version
	code := afaktup.Main(ctx, options, os.Args[1:], os.Stdout, os.Stderr)

	stop()
	os.Exit(code)
}
