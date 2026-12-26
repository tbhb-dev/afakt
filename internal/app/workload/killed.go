// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	killedStatus = 128 + int(syscall.SIGKILL)
	recordLimit  = time.Second
	recordPoll   = 20 * time.Millisecond
)

var errMemory = errors.New("if nobody killed the command, the workload may have run out of memory")

// whyKilled checks whether the workload's main process ended. The exit record
// can arrive after the command's status, so give it a moment to appear.
func whyKilled(
	ctx context.Context, local Local, workloadID string, status int, otherwise error,
) error {
	if status != killedStatus {
		return nil
	}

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

			return faults.Wrap(faults.MainProcessEndsFirst, "", cause)
		}

		remaining := time.Until(deadline)
		if remaining <= 0 {
			return otherwise
		}

		time.Sleep(min(recordPoll, remaining))
	}
}
