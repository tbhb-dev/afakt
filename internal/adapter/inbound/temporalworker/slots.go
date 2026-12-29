// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package temporalworker takes a named worker's work from Temporal, one task at a time.
// Its caller says which queue, and what to register on it.
package temporalworker

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"go.temporal.io/sdk/worker"
)

// Match the activity's 10s heartbeat interval, well below its 60s timeout.
const agentHeartbeatThrottle = 10 * time.Second

// AgentWorkerOptions returns the options of a named worker, which runs one
// launch at a time and calls wait after each launch finishes before polling for
// the next. A fatal error or slot wait failure goes to fatal and calls cancel.
func AgentWorkerOptions(
	fatal chan<- error, cancel context.CancelFunc, wait func(context.Context) error,
) (worker.Options, error) {
	var fixedOpts worker.FixedSizeTunerOptions

	defaults, err := worker.NewFixedSizeTuner(fixedOpts)
	if err != nil {
		var zero worker.Options

		return zero, fmt.Errorf("build worker tuner: %w", err)
	}

	onFatal := func(fatalErr error) {
		select {
		case fatal <- fatalErr:
		default:
		}

		cancel()
	}

	slot := new(workerSlotSupplier)
	slot.sem, slot.wait, slot.onFatal = make(chan struct{}, 1), wait, onFatal

	tuner, err := worker.NewCompositeTuner(worker.CompositeTunerOptions{
		WorkflowSlotSupplier:      defaults.GetWorkflowTaskSlotSupplier(),
		ActivitySlotSupplier:      slot,
		LocalActivitySlotSupplier: defaults.GetLocalActivitySlotSupplier(),
		NexusSlotSupplier:         defaults.GetNexusSlotSupplier(),

		SessionActivitySlotSupplier: slot,
	})
	if err != nil {
		var zero worker.Options

		return zero, fmt.Errorf("build worker tuner: %w", err)
	}

	var opts worker.Options

	// A Mac has the memory for one virtual machine. Other launches stay queued.
	opts.Tuner = tuner
	opts.DisableEagerActivities = true
	opts.MaxHeartbeatThrottleInterval = agentHeartbeatThrottle
	opts.OnFatalError = onFatal

	return opts, nil
}

// workerSlotSupplier hands out one activity slot at a time and waits for the
// worker's OS slot lock after each processed task before polling again.
type workerSlotSupplier struct {
	sem     chan struct{} // Buffer 1: empty means free, full means held.
	dirty   atomic.Bool   // Set after a processed task so the next reserve checks the lock.
	failed  atomic.Bool   // Stops other pollers from retrying wait after a fatal slot error.
	wait    func(context.Context) error
	onFatal func(error)
}

func (s *workerSlotSupplier) ReserveSlot(
	ctx context.Context, _ worker.SlotReservationInfo,
) (*worker.SlotPermit, error) {
	select {
	case <-ctx.Done():
		return nil, errors.Join(ctx.Err())
	case s.sem <- struct{}{}:
	}

	if s.failed.Load() {
		<-s.sem

		return nil, context.Canceled
	}

	if s.dirty.Load() {
		err := s.wait(ctx)
		if err != nil {
			s.failSlot(ctx, err)

			if ctx.Err() != nil {
				return nil, errors.Join(ctx.Err())
			}

			return nil, context.Canceled
		}

		s.dirty.Store(false)
	}

	return new(worker.SlotPermit), nil
}

// TryReserveSlot rejects eager activities so none bypass ReserveSlot.
func (*workerSlotSupplier) TryReserveSlot(worker.SlotReservationInfo) *worker.SlotPermit {
	return nil
}

func (s *workerSlotSupplier) MarkSlotUsed(worker.SlotMarkUsedInfo) { s.dirty.Store(true) }

func (s *workerSlotSupplier) ReleaseSlot(worker.SlotReleaseInfo) { <-s.sem }

func (*workerSlotSupplier) MaxSlots() int { return 1 }

func (s *workerSlotSupplier) failSlot(ctx context.Context, err error) {
	if ctx.Err() != nil {
		<-s.sem

		return
	}

	s.failed.Store(true)
	<-s.sem
	s.onFatal(err)
}
