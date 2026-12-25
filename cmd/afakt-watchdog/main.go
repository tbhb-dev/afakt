// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-watchdog looks at the afakt server on this computer once.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	afaktwatchdog "go.tbhb.dev/afakt/internal/cmd/afakt-watchdog/afakt-watchdog"
)

var version = "dev"

func main() {
	// If nobody can read the log anymore, a line of it mustn't end the check before the
	// restart.
	signal.Ignore(syscall.SIGPIPE)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := afaktwatchdog.Main(ctx, version, os.Args[1:], os.Stdout, os.Stderr)

	stop()
	os.Exit(code)
}
