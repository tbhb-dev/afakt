// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package temporalworker takes a named worker's work from Temporal, one task at a time.
// Its caller says which queue, and what to register on it.
package temporalworker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.temporal.io/sdk/worker"
)

// Match the activity's 10s heartbeat interval, well below its 60s timeout.
const activityHeartbeatThrottle = 10 * time.Second

// Gate guards the worker's one slot.
type Gate interface {
	// Open refuses a worker that takes no work, and otherwise looks at the slot once.
	Open(ctx context.Context) error
	// Wait returns once the slot is free, however long that takes, or ctx ends.
	Wait(ctx context.Context) error
	// Acquire gives the one permit, once no other is out and the slot is free.
	Acquire(ctx context.Context) error
	// Run says that the permit's holder now runs a task.
	Run()
	// Release takes the permit back.
	Release()
}

// PollOptions returns the options of a named worker, which runs one task at a time, and
// polls for one only with a permit of gate. A fatal error of Temporal goes to fatal.
func PollOptions(gate Gate, fatal func(error)) (worker.Options, error) {
	var fixedOpts worker.FixedSizeTunerOptions

	defaults, err := worker.NewFixedSizeTuner(fixedOpts)
	if err != nil {
		var zero worker.Options

		return zero, fmt.Errorf("build worker tuner: %w", err)
	}

	slot := slotSupplier{gate}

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
	opts.MaxHeartbeatThrottleInterval = activityHeartbeatThrottle
	opts.OnFatalError = fatal

	return opts, nil
}

// slotSupplier hands out the activity slot that the gate permits.
type slotSupplier struct{ gate Gate }

func (s slotSupplier) ReserveSlot(
	ctx context.Context, _ worker.SlotReservationInfo,
) (*worker.SlotPermit, error) {
	err := s.gate.Acquire(ctx)
	if err != nil {
		return nil, errors.Join(err)
	}

	return new(worker.SlotPermit), nil
}

// TryReserveSlot rejects eager activities so none bypass ReserveSlot.
func (slotSupplier) TryReserveSlot(worker.SlotReservationInfo) *worker.SlotPermit { return nil }

func (s slotSupplier) MarkSlotUsed(worker.SlotMarkUsedInfo) { s.gate.Run() }

func (s slotSupplier) ReleaseSlot(worker.SlotReleaseInfo) { s.gate.Release() }

func (slotSupplier) MaxSlots() int { return 1 }
