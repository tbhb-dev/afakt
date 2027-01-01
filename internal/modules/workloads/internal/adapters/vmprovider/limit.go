// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// watchLimit holds the limits of the receipt until the returned function is
// called, which says what failed.
func watchLimit(stopping *halt, attached attachment, records *recorder) func() error {
	watching, unwatch := context.WithCancel(stopping.stopped)
	failed := make(chan error, 1)

	go func() {
		failed <- endAtLimit(watching.Done(), records, func(grace time.Duration) {
			go attached.endMain(stopping, grace)
		})
	}()

	return func() error {
		unwatch()

		return <-failed
	}
}

// endAtLimit ends the workload at the deadline or time to live of its receipt,
// without a call from a worker. It first stores why, so that the instance gets
// that reason and not the exit status of its stopped process. It looks at the
// host's clock each second, which also goes on while the computer sleeps, unlike
// a timer. done ends the wait. It returns why the reason isn't stored: the
// workload ends at its limit without it, too.
func endAtLimit(
	done <-chan struct{}, records *recorder, end func(grace time.Duration),
) error {
	_, receipt, err := records.claim()
	// Without a receipt, the boot fails by itself.
	if err != nil || receipt.Deadline.IsZero() && receipt.ExpiresAt.IsZero() {
		return err
	}

	for {
		reason := workloads.Expired(time.Now(), receipt.Deadline, receipt.ExpiresAt)
		if reason != "" {
			err = records.fail(reason)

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
