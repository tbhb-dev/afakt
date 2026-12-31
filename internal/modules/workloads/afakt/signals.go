// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"context"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/signals"
)

// subscribe catches what reaches a run from the system it runs on, until the
// caller calls what it returns.
func subscribe(ctx context.Context) (run.Signals, func()) {
	var driver signals.Driver

	caught, stop := driver.Interrupts()
	named := make(chan workloads.Signal, cap(caught))
	done := make(chan struct{})

	go func() {
		for {
			select {
			case signal := <-caught:
				select {
				case named <- workloads.Signal(signal):
				default: // A third signal means no more than the second.
				}
			case <-done:
				return
			}
		}
	}()

	hangup, stopHangup, hangsUp := driver.Hangup(ctx)

	reaches := run.Signals{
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
