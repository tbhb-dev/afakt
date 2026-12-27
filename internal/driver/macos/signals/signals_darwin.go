// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package signals catches the signals that ask a program to end, on macOS.
package signals

import (
	"context"
	"os"
	"syscall"

	"go.tbhb.dev/afakt/internal/driver/signals"
)

// Driver is the signals driver for macOS.
type Driver struct{}

// Interrupts gets each Ctrl-C and SIGTERM.
func (Driver) Interrupts() (<-chan os.Signal, func()) { return signals.Interrupts() }

// Hangup returns ctx, also canceled by SIGHUP unless the caller ignores that.
func (Driver) Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	return signals.Hangup(ctx, syscall.SIGHUP)
}

// Quit gets SIGQUIT.
func (Driver) Quit() (<-chan os.Signal, func()) { return signals.Quit(syscall.SIGQUIT) }
