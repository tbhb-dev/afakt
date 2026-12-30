// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	recordLimit = time.Second
	recordPoll  = 20 * time.Millisecond
)

var errMemory = errors.New("if nobody killed the command, the workload may have run out of memory")

// whyKilled checks whether the workload's main process ended, after a command with
// [workload.KilledStatus]. The exit record can arrive after that status, so give it a
// moment to appear.
func whyKilled(
	ctx context.Context, local Local, faults Faults, workloadID string, otherwise error,
) error {
	deadline := time.Now().Add(recordLimit)

	for {
		mainStatus, ended, err := local.Exited(ctx, workloadID)
		if err != nil {
			return otherwise
		}

		if ended {
			cause := fmt.Errorf( //nolint:err113 // The fault supplies the code.
				"the workload's main process ended with status %d, and that ends every command in the workload",
				mainStatus,
			)

			return faults.MainProcessEndsFirst(cause)
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			return otherwise
		}

		time.Sleep(min(recordPoll, remaining))
	}
}
