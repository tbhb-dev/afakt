// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalworker_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/temporalworker"
)

var errRefused = errors.New("no permit")

// calledGate records what the slot supplier asks of the gate.
type calledGate struct {
	temporalworker.Gate

	calls  []string
	refuse error
}

func (g *calledGate) Acquire(context.Context) error {
	g.calls = append(g.calls, "acquire")

	return g.refuse
}

func (g *calledGate) Run()     { g.calls = append(g.calls, "run") }
func (g *calledGate) Release() { g.calls = append(g.calls, "release") }

// Safety: the one activity slot comes only from the gate, which hears of each launch and
// each release. Nothing else gives a permit.
func TestSlotSupplier(t *testing.T) {
	t.Parallel()

	var gate calledGate

	opts, err := temporalworker.PollOptions(&gate, func(error) { t.Error("a fatal error") })
	if err != nil {
		t.Fatal(err)
	}

	slot := opts.Tuner.GetActivityTaskSlotSupplier()

	permit, err := slot.ReserveSlot(t.Context(), nil)
	if err != nil || permit == nil || slot.TryReserveSlot(nil) != nil || slot.MaxSlots() != 1 {
		t.Fatalf("permit %v, %v", permit, err)
	}

	slot.MarkSlotUsed(nil)
	slot.ReleaseSlot(nil)

	gate.refuse = errRefused

	permit, err = slot.ReserveSlot(t.Context(), nil)
	if !errors.Is(err, errRefused) || permit != nil {
		t.Fatalf("without a permit of the gate: %v, %v", permit, err)
	}

	want := []string{"acquire", "run", "release", "acquire"}
	if !slices.Equal(gate.calls, want) {
		t.Errorf("asked %q, want %q", gate.calls, want)
	}
}
