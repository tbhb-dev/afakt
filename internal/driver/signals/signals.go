// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package signals catches the signals that ask a program to end, or to say what it's
// doing. The package host picks the driver of the system that a program is built for.
package signals

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// Driver is what each system's driver offers.
type Driver interface {
	// Interrupts gets each Ctrl-C and SIGTERM until the caller calls what it returns.
	// The channel has room for two, because the second one means more than the first.
	Interrupts() (<-chan os.Signal, func())
	// Hangup returns ctx, also canceled by SIGHUP. The last result is false if SIGHUP
	// can't cancel it, because the caller of the program ignores it, as nohup does, or
	// because the system doesn't have it.
	Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool)
	// Quit gets SIGQUIT, which otherwise ends the program, until the caller calls what
	// it returns. That also closes the channel. On Windows, nothing ever arrives.
	Quit() (<-chan os.Signal, func())
}

// Interrupts is [Driver.Interrupts], which is the same on every system.
func Interrupts() (<-chan os.Signal, func()) {
	const firstAndSecond = 2

	signals := make(chan os.Signal, firstAndSecond)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	return signals, func() { signal.Stop(signals) }
}

// Hangup is [Driver.Hangup] for a system where hangup is the signal.
func Hangup(
	ctx context.Context, hangup os.Signal,
) (context.Context, context.CancelFunc, bool) {
	if signal.Ignored(hangup) {
		ctx, cancel := context.WithCancel(ctx)

		return ctx, cancel, false
	}

	ctx, stop := signal.NotifyContext(ctx, hangup)

	return ctx, stop, true
}

// Quit is [Driver.Quit] for a system where quit is the signal.
func Quit(quit os.Signal) (<-chan os.Signal, func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, quit)

	// Stop comes first, because it also waits until nothing more can arrive.
	return signals, func() { signal.Stop(signals); close(signals) }
}
