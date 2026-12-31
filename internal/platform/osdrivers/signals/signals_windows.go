// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package signals

import (
	"context"
	"os"
)

const terminateMeansGone = true

func hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	ctx, cancel := context.WithCancel(ctx)

	return ctx, cancel, false
}

func quit() (<-chan os.Signal, func()) {
	signals := make(chan os.Signal)

	return signals, func() { close(signals) }
}
