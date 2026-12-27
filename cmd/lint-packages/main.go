// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command lint-packages prints which packages the Go linters check for a change.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	lintpackages "go.tbhb.dev/afakt/internal/cmd/lint-packages/lint-packages"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := lintpackages.Main(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)

	stop()
	os.Exit(code)
}
