// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// endAtLimit ends a workload at its deadline or time to live, so that it doesn't
// outlive them while no worker runs. It first stores why, for the worker that comes
// back. It looks at the host's clock each second, which also goes on while the
// computer sleeps, unlike a timer. done ends the wait without an end. It returns
// why the reason isn't stored: the workload ends at its limit without it, too.
func endAtLimit(
	done <-chan struct{}, records *recorder, end func(grace time.Duration),
) error {
	_, receipt, err := records.claim()
	// Without a receipt, the boot fails by itself.
	if err != nil || receipt.Deadline.IsZero() && receipt.ExpiresAt.IsZero() {
		return err
	}

	for {
		now := time.Now()

		reason := workloads.Expired(now, receipt.Deadline, receipt.ExpiresAt)
		if reason != "" {
			err = records.cause(reason, now)

			end(workloads.DefaultTerminationGrace)

			return err
		}

		select {
		case <-done:
			return nil
		case <-time.After(followDelay):
		}
	}
}

// cause stores the reason to end the instance, unless one is there already.
func (r *recorder) cause(reason string, at time.Time) error {
	record := caused{
		ManagedInstance: r.boot.ManagedInstance, Reason: reason, At: at.UTC().Round(0),
		Grace: workloads.DefaultTerminationGrace,
	}

	return writeFirst(r.writer, r.dir, causeRecord, record)
}
