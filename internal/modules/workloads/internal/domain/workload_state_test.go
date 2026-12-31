// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// noSuchState is a state that the rules don't know.
const noSuchState = workloads.State("no-such-state")

func finalStates() []workloads.State {
	return []workloads.State{
		workloads.WorkloadTerminating, workloads.WorkloadTerminated,
		workloads.WorkloadQuarantined, workloads.WorkloadLost,
	}
}

func inState(state workloads.State) workloads.WorkloadRecord {
	var workload workloads.WorkloadRecord

	workload.State = state

	return workload
}

func TestRunWorkload(t *testing.T) {
	t.Parallel()

	entry := progressed(2, nil)
	entry.Phase = workloads.PhaseRunning
	instance := claimed()
	instance.Reservation = 2

	for state, want := range map[workloads.State]workloads.State{
		workloads.WorkloadWaiting:      workloads.WorkloadRunning,
		workloads.WorkloadProvisioning: workloads.WorkloadRunning,
		workloads.WorkloadCreated:      workloads.WorkloadRunning,
		workloads.WorkloadRunning:      workloads.WorkloadRunning,
		workloads.WorkloadExited:       workloads.WorkloadExited,
		workloads.WorkloadTerminating:  workloads.WorkloadTerminating,
		workloads.WorkloadTerminated:   workloads.WorkloadTerminated,
		workloads.WorkloadQuarantined:  workloads.WorkloadQuarantined,
		workloads.WorkloadLost:         workloads.WorkloadLost,
		noSuchState:                    noSuchState,
	} {
		after, changed := domain.RunWorkload(inState(state), instance, entry)
		if after.State != want || changed != (state != want) {
			t.Errorf("%s: %s, %t", state, after.State, changed)
		}
	}

	waiting, other, preparing := instance, entry, entry
	waiting.State = workloads.InstanceReserved
	other.Reservation = 1
	preparing.Phase = workloads.PhaseStarting

	for name, test := range map[string]struct {
		instance domain.InstanceRecord
		entry    workloads.InstanceReport
	}{
		"without a claim":     {waiting, entry},
		"another reservation": {instance, other},
		"not running yet":     {instance, preparing},
	} {
		_, changed := domain.RunWorkload(
			inState(workloads.WorkloadProvisioning), test.instance, test.entry,
		)
		if changed {
			t.Errorf("%s changed the workload", name)
		}
	}
}

func TestExitWorkload(t *testing.T) {
	t.Parallel()

	ended := claimed()
	ended.State = workloads.InstanceEnded

	for state, want := range map[workloads.State]workloads.State{
		workloads.WorkloadWaiting:      workloads.WorkloadExited,
		workloads.WorkloadProvisioning: workloads.WorkloadExited,
		workloads.WorkloadCreated:      workloads.WorkloadExited,
		workloads.WorkloadRunning:      workloads.WorkloadExited,
		workloads.WorkloadExited:       workloads.WorkloadExited,
		workloads.WorkloadTerminating:  workloads.WorkloadTerminating,
		workloads.WorkloadTerminated:   workloads.WorkloadTerminated,
		workloads.WorkloadQuarantined:  workloads.WorkloadQuarantined,
		workloads.WorkloadLost:         workloads.WorkloadLost,
		noSuchState:                    noSuchState,
	} {
		after, changed := domain.ExitWorkload(inState(state), ended)
		if after.State != want || changed != (state != want) {
			t.Errorf("%s: %s, %t", state, after.State, changed)
		}
	}

	if _, changed := domain.ExitWorkload(inState(workloads.WorkloadRunning), claimed()); changed {
		t.Error("an instance that hasn't ended changed the workload")
	}
}

// life is one workload with each instance that it has had.
type life struct {
	workload  workloads.WorkloadRecord
	instances []domain.InstanceRecord
	// final is the final state that the workload got, if it has one.
	final workloads.State
}

func waitingInstance() domain.InstanceRecord {
	var instance domain.InstanceRecord

	instance.State = workloads.InstanceWaiting

	return instance
}

func (l *life) last() *domain.InstanceRecord { return &l.instances[len(l.instances)-1] }

// add gives the workload its next instance, once the one before has ended.
func (l *life) add(*rapid.T) {
	if l.last().State == workloads.InstanceEnded {
		l.instances = append(l.instances, waitingInstance())
	}
}

func (l *life) reserve(*rapid.T) {
	if domain.Reservable(l.workload, *l.last(), "w", now()) {
		l.workload, *l.last() = domain.Reserve(l.workload, *l.last(), "w", 1, now())
	}
}

func (l *life) claim(*rapid.T) {
	if l.last().State != workloads.InstanceReserved || !domain.Claimable(l.workload) {
		return
	}

	var claim workloads.Claim

	claim.WorkerID = "w"
	*l.last(), l.workload = domain.ClaimInstance(*l.last(), l.workload, claim, 1, now())
}

// report brings an entry about any of the instances, also about an old one.
func (l *life) report(run *rapid.T) {
	instance := &l.instances[rapid.IntRange(0, len(l.instances)-1).Draw(run, "instance")]

	var entry workloads.InstanceReport

	entry.Reservation = instance.Reservation - rapid.Int64Range(0, 1).Draw(run, "older")
	entry.Phase = rapid.SampledFrom([]workloads.Phase{
		workloads.PhasePreparing, workloads.PhaseStarting, workloads.PhaseRunning,
		workloads.PhaseEnding,
	}).Draw(run, "phase")

	*instance, _ = domain.ApplyEntry(*instance, entry, now())
	l.workload, _ = domain.RunWorkload(l.workload, *instance, entry)
}

// end ends the open instance, as a result, a stop, a lost worker and a removal do.
func (l *life) end(run *rapid.T) {
	after, changed := domain.End(*l.last(), drawEnding(run), now())
	if changed {
		*l.last() = after
		l.workload, _ = domain.ExitWorkload(l.workload, after)
	}
}

func (l *life) refuse(run *rapid.T) {
	if l.last().State != workloads.InstanceReserved {
		return
	}

	reason := rapid.SampledFrom([]string{domain.DiskFull, domain.ImageNotFound}).Draw(run, "reason")
	*l.last() = domain.RefuseInstance(*l.last(), "name", reason, "", now())
	l.workload, _ = domain.ExitWorkload(l.workload, *l.last())
}

// finish gives the workload a final state, as something else than an instance does.
func (l *life) finish(run *rapid.T) {
	if l.final == "" {
		l.final = rapid.SampledFrom(finalStates()).Draw(run, "final")
		l.workload.State = l.final
	}
}

func (l *life) check(run *rapid.T) {
	state := l.workload.State

	if l.final != "" && state != l.final {
		run.Fatalf("a final state changed")
	}

	if l.last().State == workloads.InstanceEnded && state != workloads.WorkloadExited &&
		!slices.Contains(finalStates(), state) {
		run.Fatalf("the last instance has ended, and the workload hasn't exited")
	}
}

// Safety: over any order of claims, reports and ends, a workload whose last instance
// has ended is never provisioning or running, and a final state never changes.
func TestWorkloadFollowsItsInstances(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		model := &life{
			workload:  inState(workloads.WorkloadWaiting),
			instances: []domain.InstanceRecord{waitingInstance()}, final: "",
		}

		run.Repeat(map[string]func(*rapid.T){
			"add": model.add, "reserve": model.reserve, "claim": model.claim,
			"report": model.report, "end": model.end, "refuse": model.refuse,
			"finish": model.finish, "": model.check,
		})
	})
}
