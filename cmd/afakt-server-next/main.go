// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command afakt-server-next runs the afakt server.
package main

import (
	"context"
	"os"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/signals"
)

var version = "dev"

const (
	exitSIGINT  = 130 // 128 + SIGINT
	exitSIGTERM = 143 // 128 + SIGTERM
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	interrupts, stopSignals := signals.Driver{}.Interrupts()

	// The first signal starts a clean shutdown. A second signal exits at once.
	go func() {
		<-interrupts
		cancel()

		sig := <-interrupts
		if sig == signals.Terminate {
			os.Exit(exitSIGTERM)
		}

		os.Exit(exitSIGINT)
	}()

	code := run(ctx, cli.Current(version), defaultModules())

	stopSignals()
	cancel()
	os.Exit(code)
}
