// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run

import (
	"context"

	module "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/signals"
)

// Subscribe catches what reaches a run from the system it runs on, until the
// caller calls what it returns.
func Subscribe(ctx context.Context) (Signals, func()) {
	var driver signals.Driver

	caught, stop := driver.Interrupts()
	named := make(chan module.Signal, cap(caught))
	done := make(chan struct{})

	go func() {
		for {
			select {
			case signal := <-caught:
				select {
				case named <- module.Signal(signal):
				default: // A third signal means no more than the second.
				}
			case <-done:
				return
			}
		}
	}()

	hangup, stopHangup, hangsUp := driver.Hangup(ctx)

	reaches := Signals{
		Interrupts: named, Gone: nil, TerminateMeansGone: driver.TerminateMeansGone(),
	}
	// Without a SIGHUP to catch, as under nohup, nothing says so.
	if hangsUp {
		reaches.Gone = hangup.Done()
	}

	return reaches, func() {
		stopHangup()
		close(done)
		stop()
	}
}
