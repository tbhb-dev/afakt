// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-server runs the afakt server.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	afaktserver "go.tbhb.dev/afakt/internal/cmd/afakt-server/afakt-server"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	streams := service.Streams{Stdout: os.Stdout, Stderr: os.Stderr, LookupEnv: os.LookupEnv}
	code := afaktserver.Main(ctx, version, os.Args[1:], streams)

	stop()
	os.Exit(code)
}
