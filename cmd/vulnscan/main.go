// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command vulnscan lists the known vulnerabilities in the lock files.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"go.tbhb.dev/afakt/internal/cmd/vulnscan/vulnscan"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := vulnscan.Main(ctx, os.Args[1:], os.Stdout, os.Stderr)

	stop()
	os.Exit(code)
}
