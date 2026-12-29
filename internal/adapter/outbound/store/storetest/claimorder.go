// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// booking is one start under test, and what its claims have answered.
type booking struct {
	start  string
	number int
	// receipts has the receipt of each claimed reservation, without its stop, and
	// holders the worker that may boot it.
	receipts map[int]worker.Receipt
	holders  map[string]bool
}

// claimModel drives reservations, claims, repetitions, withdrawals, runs and
// removals in any order.
type claimModel struct {
	reservations

	members []*testWorker
	removed map[*testWorker]bool
	starts  []*booking
	sent    []worker.Claim
}

func (m *claimModel) reserveOne(t *testing.T, run *rapid.T) {
	t.Helper()

	one := rapid.SampledFrom(m.starts).Draw(run, "start")
	member := rapid.SampledFrom(m.members).Draw(run, "worker")

	got := m.read(run.Context(), t, one.start)
	free := got.State == workload.StartWaiting || got.State == workload.StartWithdrawn

	if !free || m.removed[member] {
		return
	}

	one.number++
	m.reserve(run.Context(), t, one.start, member, one.number)
}

// claimOne sends a claim that can be stale in each of its parts.
func (m *claimModel) claimOne(t *testing.T, run *rapid.T) {
	t.Helper()

	one := rapid.SampledFrom(m.starts).Draw(run, "start")
	member := rapid.SampledFrom(m.members).Draw(run, "worker")
	claim := worker.Claim{
		StartID: one.start, WorkerID: member.id,
		Run:         uint64(max(member.report.Run-rapid.IntRange(0, 1).Draw(run, "old run"), 1)),
		Reservation: uint64(max(one.number-rapid.IntRange(0, 1).Draw(run, "old number"), 1)),
	}
	m.send(run.Context(), t, run, one, claim)
}

func (m *claimModel) repeat(t *testing.T, run *rapid.T) {
	t.Helper()

	if len(m.sent) == 0 {
		return
	}

	claim := rapid.SampledFrom(m.sent).Draw(run, "claim")

	for _, one := range m.starts {
		if one.start == claim.StartID {
			m.send(run.Context(), t, run, one, claim)
		}
	}
}

func (m *claimModel) send(
	ctx context.Context, t *testing.T, run *rapid.T, one *booking, claim worker.Claim,
) {
	t.Helper()

	m.sent = append(m.sent, claim)

	answer, err := m.records.Claim(ctx, claim)
	if errors.Is(err, worker.ErrClaimRefused) {
		return
	}

	if err != nil {
		run.Fatal(err)
	}

	if answer.Ended != nil {
		return
	}

	receipt := answer.Receipt
	receipt.Stopped = false
	number := int(claim.Reservation) //nolint:gosec // A test's small number.

	if known, claimed := one.receipts[number]; claimed && known != receipt {
		run.Fatalf("the receipt changed from %+v to %+v", known, receipt)
	}

	one.receipts[number] = receipt
	one.holders[claim.WorkerID] = true

	if len(one.receipts) > 1 || len(one.holders) > 1 {
		run.Fatalf("%d receipts for %d workers", len(one.receipts), len(one.holders))
	}

	if got := m.read(ctx, t, one.start); got.WorkerID != claim.WorkerID {
		run.Fatalf("%s has a receipt for another worker's start", claim.WorkerID)
	}
}

func (m *claimModel) withdrawOne(t *testing.T, run *rapid.T) {
	t.Helper()

	one := rapid.SampledFrom(m.starts).Draw(run, "start")
	_, err := m.database.ExecContext(run.Context(), withdraw, m.key("workload_start", one.start))
	must(t, err)
}

func (m *claimModel) newRun(t *testing.T, run *rapid.T) {
	t.Helper()

	member := rapid.SampledFrom(m.members).Draw(run, "worker")
	if m.removed[member] {
		return
	}

	member.report.Run++
	member.report.Sequence = 1
	must(t, m.records.SaveWorkerReport(run.Context(), member.report))
}

func (m *claimModel) removeOne(t *testing.T, run *rapid.T) {
	t.Helper()

	member := rapid.SampledFrom(m.members).Draw(run, "worker")
	if m.removed[member] {
		return
	}

	_, err := m.records.RemoveWorker(run.Context(), member.id, 1,
		rapid.Bool().Draw(run, "force"))
	if _, is := errors.AsType[*worker.HasWorkloadsError](err); is {
		return
	}

	must(t, err)

	m.removed[member] = true
}

// Safety: over any order, each reservation has at most one claim, at most one
// worker may boot a start, and no receipt ever changes.
func checkAnyClaimOrder(t *testing.T, fixture reservations) {
	t.Helper()

	rapid.Check(t, func(run *rapid.T) {
		model := &claimModel{
			reservations: fixture, removed: map[*testWorker]bool{},
			members: []*testWorker{fixture.worker(t), fixture.worker(t)},
			starts:  nil, sent: nil,
		}

		for range 2 {
			model.starts = append(model.starts, &booking{
				start: fixture.start(run.Context(), t), number: 0,
				receipts: map[int]worker.Receipt{}, holders: map[string]bool{},
			})
		}

		action := func(act func(*testing.T, *rapid.T)) func(*rapid.T) {
			return func(run *rapid.T) { act(t, run) }
		}
		run.Repeat(map[string]func(*rapid.T){
			"reserve": action(model.reserveOne), "claim": action(model.claimOne),
			"claim again": action(model.claimOne), "repeat": action(model.repeat),
			"withdraw": action(model.withdrawOne), "run": action(model.newRun),
			"remove": action(model.removeOne),
		})
	})
}
