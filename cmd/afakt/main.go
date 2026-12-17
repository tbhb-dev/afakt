// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"go.tbhb.dev/afakt/internal/bootstrap/cli"
	"go.tbhb.dev/afakt/internal/bootstrap/server"
	"go.tbhb.dev/afakt/internal/bootstrap/worker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.LookupEnv, server.Run, worker.Run)

	stop()
	os.Exit(code)
}
