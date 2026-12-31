// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// noSuchPhase is a phase that the rules don't know.
const noSuchPhase = workloads.WorkloadPhase("no-such-phase")

// pastActive are the phases that something else than the end of an instance gives.
func pastActive() []workloads.WorkloadPhase {
	return []workloads.WorkloadPhase{
		workloads.WorkloadTerminating, workloads.WorkloadTerminated, workloads.WorkloadLost,
	}
}

func inPhase(phase workloads.WorkloadPhase) workloads.WorkloadRecord {
	var workload workloads.WorkloadRecord

	workload.Phase = phase

	return workload
}

func TestFinishWorkload(t *testing.T) {
	t.Parallel()

	ended := claimed()
	ended.State = workloads.InstanceEnded

	for phase, want := range map[workloads.WorkloadPhase]workloads.WorkloadPhase{
		workloads.WorkloadActive:      workloads.WorkloadFinished,
		workloads.WorkloadFinished:    workloads.WorkloadFinished,
		workloads.WorkloadTerminating: workloads.WorkloadTerminating,
		workloads.WorkloadTerminated:  workloads.WorkloadTerminated,
		workloads.WorkloadLost:        workloads.WorkloadLost,
		noSuchPhase:                   noSuchPhase,
	} {
		after, changed := domain.FinishWorkload(inPhase(phase), ended)
		if after.Phase != want || changed != (phase != want) {
			t.Errorf("%s: %s, %t", phase, after.Phase, changed)
		}
	}

	if _, changed := domain.FinishWorkload(inPhase(workloads.WorkloadActive), claimed()); changed {
		t.Error("an instance that hasn't ended changed the workload")
	}
}

// life is one workload with each instance that was recorded for it.
type life struct {
	workload  workloads.WorkloadRecord
	instances []domain.InstanceRecord
	// final is the phase past active and finished that the workload got, if it has one.
	final workloads.WorkloadPhase
	// seen is the last phase that the first instance showed.
	seen workloads.InstancePhase
}

func waitingInstance() domain.InstanceRecord {
	var instance domain.InstanceRecord

	instance.State = workloads.InstanceWaiting

	return instance
}

func (l *life) last() *domain.InstanceRecord { return &l.instances[len(l.instances)-1] }

// add records another instance once the one before has ended, as nothing in the
// store does, so that the rules have one to refuse.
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
	if rapid.Bool().Draw(run, "started") {
		entry.StartedAt = now()
	}

	*instance, _ = domain.ApplyEntry(*instance, entry, now())
}

// result records how the main process of the claimed instance ended.
func (l *life) result(run *rapid.T) {
	if l.last().State == workloads.InstanceClaimed {
		*l.last(), _ = domain.RecordOutcome(*l.last(), drawResult(run))
	}
}

func (l *life) stop(*rapid.T) {
	if domain.StopOf(*l.last()) == domain.StopMarks {
		*l.last() = domain.MarkStop(*l.last(), 2, time.Second, now())
	}
}

// end ends the open instance, as a result, a stop, a lost worker and a removal do.
func (l *life) end(run *rapid.T) {
	after, changed := domain.End(*l.last(), drawEnding(run), now())
	if changed {
		*l.last() = after
		l.workload, _ = domain.FinishWorkload(l.workload, after)
	}
}

func (l *life) refuse(run *rapid.T) {
	if l.last().State != workloads.InstanceReserved {
		return
	}

	reason := rapid.SampledFrom([]string{domain.DiskFull, domain.ImageNotFound}).Draw(run, "reason")
	*l.last() = domain.RefuseInstance(*l.last(), "name", reason, "", now())
	l.workload, _ = domain.FinishWorkload(l.workload, *l.last())
}

// terminate gives the workload a later phase, as a delete or a removal does.
func (l *life) terminate(run *rapid.T) {
	if l.final == "" {
		l.final = rapid.SampledFrom(pastActive()).Draw(run, "final")
		l.workload.Phase = l.final
	}
}

func (l *life) check(run *rapid.T) {
	l.checkWorkload(run)
	l.checkBoots(run)
	l.checkInstance(run)
}

func (l *life) checkWorkload(run *rapid.T) {
	phase := l.workload.Phase
	ended := l.instances[0].State == workloads.InstanceEnded

	switch {
	case l.final != "" && phase != l.final:
		run.Fatalf("the phase %s became %s", l.final, phase)
	case l.final == "" && ended && phase != workloads.WorkloadFinished:
		run.Fatalf("the instance has ended, and the workload is %s", phase)
	case l.final == "" && !ended && phase != workloads.WorkloadActive:
		run.Fatalf("the instance is open, and the workload is %s", phase)
	}
}

// checkBoots holds every later instance against what it may do.
func (l *life) checkBoots(run *rapid.T) {
	for _, further := range l.instances[1:] {
		if further.WorkerID != "" {
			run.Fatalf("an ended workload got another boot")
		}
	}
}

// checkInstance holds the first instance's phase against what came before.
func (l *life) checkInstance(run *rapid.T) {
	instance := l.instances[0]
	phase, _ := instance.Status()
	rank := map[workloads.InstancePhase]int{
		workloads.InstancePhaseWaiting: 0, workloads.InstancePhaseProvisioning: 1,
		workloads.InstancePhaseRunning: 2, workloads.InstancePhaseStopping: 3,
		workloads.InstancePhaseSucceeded: 4, workloads.InstancePhaseFailed: 4,
		workloads.InstancePhaseLost: 4,
	}
	final := rank[phase] == rank[workloads.InstancePhaseFailed]

	switch {
	case rank[phase] < rank[l.seen]:
		run.Fatalf("the phase went back from %s to %s", l.seen, phase)
	case rank[l.seen] == rank[workloads.InstancePhaseFailed] && phase != l.seen:
		run.Fatalf("the final phase %s became %s", l.seen, phase)
	case final != (instance.State == workloads.InstanceEnded):
		run.Fatalf("%s, and the instance is %s", phase, instance.State)
	case phase == workloads.InstancePhaseSucceeded && instance.Outcome != workloads.OutcomeSucceeded:
		run.Fatalf("succeeded with the outcome %q", instance.Outcome)
	case phase == workloads.InstancePhaseRunning && instance.StartedAt.IsZero():
		run.Fatalf("running without a start of the main process")
	}

	l.seen = phase
}

// Safety: over any order of claims, reports, stops and ends, a workload is active
// exactly while its one instance is open and nothing has terminated or lost it, an
// ended workload gets no other boot, and an instance's phase only goes forward and
// is final exactly once it has ended.
func TestWorkloadFollowsItsInstance(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		model := &life{
			workload:  inPhase(workloads.WorkloadActive),
			instances: []domain.InstanceRecord{waitingInstance()}, final: "",
			seen: workloads.InstancePhaseWaiting,
		}

		run.Repeat(map[string]func(*rapid.T){
			"add": model.add, "reserve": model.reserve, "claim": model.claim,
			"report": model.report, "result": model.result, "stop": model.stop,
			"end": model.end, "refuse": model.refuse, "terminate": model.terminate,
			"": model.check,
		})
	})
}
