// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// booking is one instance under test, and what its claims have answered.
type booking struct {
	instance string
	number   int
	// receipts has the receipt of each claimed reservation, without its stop, and
	// holders the worker that may boot it.
	receipts map[int64]workloads.Receipt
	holders  map[string]bool
}

// claimModel drives reservations, claims, repetitions, withdrawals, runs and
// removals in any order.
type claimModel struct {
	reservations

	members   []*testWorker
	removed   map[*testWorker]bool
	instances []*booking
	sent      []workloads.Claim
}

func (m *claimModel) reserveOne(t *testing.T, run *rapid.T) {
	t.Helper()

	one := rapid.SampledFrom(m.instances).Draw(run, "instance")
	member := rapid.SampledFrom(m.members).Draw(run, "worker")

	got := m.read(run.Context(), t, one.instance)
	free := got.State == workloads.InstanceWaiting || got.State == workloads.InstanceWithdrawn

	if !free || m.removed[member] {
		return
	}

	for _, other := range m.instances {
		instance := m.read(run.Context(), t, other.instance)
		if instance.State == workloads.InstanceReserved && instance.WorkerID == member.id {
			return
		}
	}

	one.number++
	m.reserve(run.Context(), t, one.instance, member, one.number)
}

// claimOne sends a claim that can be stale in each of its parts.
func (m *claimModel) claimOne(t *testing.T, run *rapid.T) {
	t.Helper()

	one := rapid.SampledFrom(m.instances).Draw(run, "instance")
	member := rapid.SampledFrom(m.members).Draw(run, "worker")
	claim := workloads.Claim{
		InstanceID: one.instance, WorkerID: member.id,
		Run:         max(member.report.Run-rapid.Int64Range(0, 1).Draw(run, "old run"), 1),
		Reservation: max(int64(one.number)-rapid.Int64Range(0, 1).Draw(run, "old number"), 1),
	}
	m.send(run.Context(), t, run, one, claim)
}

func (m *claimModel) repeat(t *testing.T, run *rapid.T) {
	t.Helper()

	if len(m.sent) == 0 {
		return
	}

	claim := rapid.SampledFrom(m.sent).Draw(run, "claim")

	for _, one := range m.instances {
		if one.instance == claim.InstanceID {
			m.send(run.Context(), t, run, one, claim)
		}
	}
}

func (m *claimModel) send(
	ctx context.Context, t *testing.T, run *rapid.T, one *booking, claim workloads.Claim,
) {
	t.Helper()

	m.sent = append(m.sent, claim)

	answer, err := m.records.Claim(ctx, claim)
	for _, refusal := range []error{
		workloads.ErrClaimRefused, workloads.ErrRunSuperseded, workloads.ErrWorkloadNotFound,
	} {
		if errors.Is(err, refusal) {
			return
		}
	}

	if err != nil {
		run.Fatal(err)
	}

	if answer.Ended != nil {
		return
	}

	receipt := answer.Receipt
	receipt.Stopped = false
	number := claim.Reservation

	if known, claimed := one.receipts[number]; claimed && !reflect.DeepEqual(known, receipt) {
		run.Fatalf("the receipt changed from %+v to %+v", known, receipt)
	}

	one.receipts[number] = receipt
	one.holders[claim.WorkerID] = true

	if len(one.receipts) > 1 || len(one.holders) > 1 {
		run.Fatalf("%d receipts for %d workers", len(one.receipts), len(one.holders))
	}

	if got := m.read(ctx, t, one.instance); got.WorkerID != claim.WorkerID {
		run.Fatalf("%s has a receipt for another worker's instance", claim.WorkerID)
	}
}

func (m *claimModel) withdrawOne(t *testing.T, run *rapid.T) {
	t.Helper()

	one := rapid.SampledFrom(m.instances).Draw(run, "instance")
	_, err := m.database.ExecContext(
		run.Context(),
		withdraw,
		m.key("workload_instance", one.instance),
	)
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
	if _, is := errors.AsType[*workloads.HasWorkloadsError](err); is {
		return
	}

	must(t, err)

	m.removed[member] = true
}

// Safety: over any order, each reservation has at most one claim, at most one
// worker may boot an instance, and no receipt ever changes.
func checkAnyClaimOrder(t *testing.T, fixture reservations) {
	t.Helper()

	rapid.Check(t, func(run *rapid.T) {
		model := &claimModel{
			reservations: fixture, removed: map[*testWorker]bool{},
			members:   []*testWorker{fixture.worker(t), fixture.worker(t)},
			instances: nil, sent: nil,
		}

		for range 2 {
			model.instances = append(model.instances, &booking{
				instance: fixture.instance(run.Context(), t), number: 0,
				receipts: map[int64]workloads.Receipt{}, holders: map[string]bool{},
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
