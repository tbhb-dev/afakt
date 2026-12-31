// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package signals

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

const terminateMeansGone = false

func hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	if signal.Ignored(syscall.SIGHUP) {
		ctx, cancel := context.WithCancel(ctx)

		return ctx, cancel, false
	}

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGHUP)

	return ctx, stop, true
}

func quit() (<-chan os.Signal, func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGQUIT)

	// Stop comes first, because it also waits until nothing more can arrive.
	return signals, func() { signal.Stop(signals); close(signals) }
}
