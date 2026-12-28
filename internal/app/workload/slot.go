// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Slot is the place that a named worker has for one workload at a time.
type Slot interface {
	// Wait returns once no workload of this worker is left.
	Wait(ctx context.Context, log func(string, ...any), worker string) error
}

// WorkerSlot is the slot of a worker on one platform.
type WorkerSlot struct {
	Slot

	Platform string // As a release names it, such as darwin_arm64.
}

// Wait refuses a platform that can't run a named worker, before it waits for anything.
func (s WorkerSlot) Wait(ctx context.Context, log func(string, ...any), worker string) error {
	err := workload.CheckWorkerPlatform(s.Platform)
	if err == nil {
		err = s.Slot.Wait(ctx, log, worker)
	}

	return errors.Join(err)
}
