// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"go.tbhb.dev/afakt/internal/cmd/afakt/afakt"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := afakt.Main(ctx, afakt.BuildInfo{Version: version}, os.Args[1:], os.Stdout, os.Stderr)

	stop()
	os.Exit(code)
}
