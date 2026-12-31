// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/signals"
)

// subscribe catches what reaches a run from the system it runs on, until the
// caller calls what it returns.
//
// This package doesn't import context: once it does, contextcheck reports the
// whole command tree that it registers.
func subscribe() (run.Signals, func()) {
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

	gone, stopGone := driver.Gone()
	reaches := run.Signals{
		Interrupts: named, Gone: gone, TerminateMeansGone: driver.TerminateMeansGone(),
	}

	return reaches, func() {
		stopGone()
		close(done)
		stop()
	}
}
