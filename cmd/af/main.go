// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command af provides the agent command line.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"go.tbhb.dev/afakt/internal/cmd/af/af"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := af.Main(ctx, os.Args[1:], os.Stdout, os.Stderr, version)

	stop()
	os.Exit(code)
}
