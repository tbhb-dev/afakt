// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-workload-proxy-next is afakt-workload-proxy of the new tree of RFC 0018. It holds the connection of
// one boot of one workload's guest, and carries the connections of its programs. The supervisor of the workload starts
// it, and hands it what it needs on standard input and on two descriptors.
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
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, cli.Current(version))

	stop()
	os.Exit(code)
}
