// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// endAtLimit ends a workload at its deadline or time to live, so that it doesn't
// outlive them while no worker runs. It first stores why, for the worker that comes
// back. It looks at the host's clock each second, which also goes on while the
// computer sleeps, unlike a timer. done ends the wait without an end.
func endAtLimit(done <-chan struct{}, records *recorder, end func(grace time.Duration)) {
	_, receipt, err := records.claim()
	// Without a receipt, the boot fails by itself.
	if err != nil || receipt.Deadline.IsZero() && receipt.ExpiresAt.IsZero() {
		return
	}

	for {
		now := time.Now()

		reason := workloads.Expired(now, receipt.Deadline, receipt.ExpiresAt)
		if reason != "" {
			records.cause(reason, now)
			end(workloads.DefaultTerminationGrace)

			return
		}

		select {
		case <-done:
			return
		case <-time.After(followDelay):
		}
	}
}

// cause stores the reason to end the instance, unless one is there already.
func (r *recorder) cause(reason string, at time.Time) {
	record := caused{
		ManagedInstance: r.boot.ManagedInstance, Reason: reason, At: at.UTC().Round(0),
		Grace: workloads.DefaultTerminationGrace,
	}

	err := writeFirst(r.writer, r.dir, causeRecord, record)
	// ast-grep-ignore: fault-handling-002 -- The workload ends at its limit, also without the record.
	if err != nil {
		slog.Error("the reason of the end not recorded", "folder", r.dir, "reason", err)
	}
}
