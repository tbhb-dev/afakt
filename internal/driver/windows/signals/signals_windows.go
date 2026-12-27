// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package signals catches Ctrl-C on Windows, which has no SIGHUP or SIGQUIT.
package signals

import (
	"context"
	"os"

	"go.tbhb.dev/afakt/internal/driver/signals"
)

// Driver is the signals driver for Windows.
type Driver struct{}

// Interrupts gets each Ctrl-C, and SIGTERM when the console closes.
func (Driver) Interrupts() (<-chan os.Signal, func()) { return signals.Interrupts() }

// Hangup returns ctx with a function that cancels it.
func (Driver) Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	ctx, cancel := context.WithCancel(ctx)

	return ctx, cancel, false
}

// Quit returns a channel that nothing arrives on.
func (Driver) Quit() (<-chan os.Signal, func()) {
	signals := make(chan os.Signal)

	return signals, func() { close(signals) }
}
