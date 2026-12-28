// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package signals catches the signals that ask a program to end, or to say what it's
// doing.
package signals

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// Driver catches the signals of the system that a program is built for.
type Driver struct{}

// Interrupts gets each Ctrl-C and SIGTERM until the caller calls what it returns. On
// Windows, SIGTERM arrives when the console closes. The channel has room for two, because
// the second one means more than the first.
func (Driver) Interrupts() (<-chan os.Signal, func()) {
	const firstAndSecond = 2

	signals := make(chan os.Signal, firstAndSecond)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	return signals, func() { signal.Stop(signals) }
}

// Hangup returns ctx, also canceled by SIGHUP. The last result is false if SIGHUP can't
// cancel it, because the caller of the program ignores it, as nohup does, or because the
// system doesn't have it.
func (Driver) Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	return hangup(ctx)
}

// Quit gets SIGQUIT, which otherwise ends the program, until the caller calls what it
// returns. That also closes the channel. On Windows, nothing ever arrives.
func (Driver) Quit() (<-chan os.Signal, func()) { return quit() }
