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

// holdingWorker is the worker that claims the model's workload.
const holdingWorker = "worker"

// deletionModel is one workload, and what its worker has been told and has said.
type deletionModel struct {
	workload workloads.WorkloadRecord
	number   int64
	// claimed says that a worker has claimed it, so it may have files there.
	claimed bool
}

func (m *deletionModel) now() time.Time { return time.Unix(100+m.number, 0) }

func (m *deletionModel) request(*rapid.T) {
	m.workload, _ = domain.RequestDeletion(m.workload, m.now())
}

// release is what the server does once a wanted workload has no open instance.
func (m *deletionModel) release(run *rapid.T) {
	if !domain.Unwanted(m.workload) {
		return
	}

	holder, reserver := "", ""
	if m.claimed {
		holder = holdingWorker
	} else if rapid.Bool().Draw(run, "a reservation") {
		reserver = "reserver"
	}

	m.workload, _ = domain.RequestDeletion(m.workload, m.now())

	released, changed := domain.Release(m.workload, holder, reserver, m.now())
	if changed && released.DeletionWorkerID != "" {
		m.number++
		released.DeletionControl = m.number
	}

	m.workload = released
}

func (m *deletionModel) claim(*rapid.T) {
	if !domain.Claimable(m.workload) {
		return
	}

	m.claimed, m.workload.WorkerID = true, holdingWorker
	m.workload.State = workloads.WorkloadRunning
}

func (m *deletionModel) exit(*rapid.T) {
	var instance domain.InstanceRecord

	instance.State = workloads.InstanceEnded
	m.workload, _ = domain.ExitWorkload(m.workload, instance)
}

// confirm is a worker's word about some deletion, current, late or another's.
func (m *deletionModel) confirm(run *rapid.T) {
	report := workloads.DeletionReport{
		WorkerID: rapid.SampledFrom([]string{holdingWorker, "reserver"}).Draw(run, "from"),
		Number:   rapid.Int64Range(0, m.number+1).Draw(run, "number"),
		Run:      1, WorkloadID: "workload", Left: nil,
	}
	if rapid.Bool().Draw(run, "files left") {
		report.Left = &workloads.FilesLeft{Path: "/disk", Reason: "locked"}
	}

	before := m.workload
	after, counts := domain.ConfirmDeletion(before, report, m.now())

	current := report.WorkerID == before.DeletionWorkerID && report.Number == before.DeletionControl
	if counts != current {
		run.Fatalf("a confirmation counts: %v, and %v is out", counts, before.DeletionControl)
	}

	// Files left are never a deletion.
	if report.Left != nil && before.State != workloads.WorkloadTerminated &&
		after.State == workloads.WorkloadTerminated {
		run.Fatalf("terminated with files left")
	}

	m.workload = after
}

// check holds after each step: a workload that a worker holds is terminated only
// by that worker's word, and a wanted one takes no claim.
func (m *deletionModel) check(run *rapid.T, before workloads.WorkloadRecord) {
	after := m.workload

	if before.State == workloads.WorkloadTerminated && after.State != before.State {
		run.Fatalf("a deleted workload came back as %s", after.State)
	}

	if !before.TerminationRequestedAt.IsZero() &&
		!after.TerminationRequestedAt.Equal(before.TerminationRequestedAt) {
		run.Fatalf("the request was forgotten or moved")
	}

	if !after.TerminationRequestedAt.IsZero() && domain.Claimable(after) {
		run.Fatalf("a wanted workload takes a claim")
	}

	terminated := after.State == workloads.WorkloadTerminated
	if terminated != !after.TerminatedAt.IsZero() || terminated && after.EndedAt.IsZero() {
		run.Fatalf("terminated at %v, ended at %v", after.TerminatedAt, after.EndedAt)
	}
}

func TestDeletionProperties(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		model := new(deletionModel)
		model.workload.State = workloads.WorkloadWaiting

		if rapid.Bool().Draw(run, "created to be deleted") {
			model.workload.Spec = `{"deleteWhenEnded":true}`
		}

		steps := []func(*rapid.T){
			model.request, model.release, model.claim, model.exit, model.confirm,
		}

		for range rapid.IntRange(1, 25).Draw(run, "steps") {
			before := model.workload

			steps[rapid.IntRange(0, len(steps)-1).Draw(run, "step")](run)
			model.check(run, before)

			// Only the holder's word terminates what it holds.
			if model.claimed && before.State != workloads.WorkloadTerminated &&
				model.workload.State == workloads.WorkloadTerminated &&
				before.DeletionWorkerID != holdingWorker {
				run.Fatalf("terminated without the word of its worker: %+v", before)
			}
		}
	})
}

// A workload that's to be deleted is one that somebody asked about, or that was
// created so, and that isn't deleted yet.
func TestUnwanted(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		state     workloads.State
		spec      workloads.StoredSpec
		requested time.Time
		want      bool
	}{
		"kept":         {workloads.WorkloadExited, `{}`, time.Time{}, false},
		"asked":        {workloads.WorkloadExited, `{}`, time.Unix(1, 0), true},
		"created so":   {workloads.WorkloadRunning, `{"deleteWhenEnded":true}`, time.Time{}, true},
		"unreadable":   {workloads.WorkloadExited, `{`, time.Time{}, false},
		"deleted":      {workloads.WorkloadTerminated, `{}`, time.Unix(1, 0), false},
		"lost, asked":  {workloads.WorkloadLost, `{}`, time.Unix(1, 0), true},
		"lost, unsaid": {workloads.WorkloadLost, `{}`, time.Time{}, false},
	} {
		var workload workloads.WorkloadRecord

		workload.State, workload.Spec = test.state, test.spec
		workload.TerminationRequestedAt = test.requested

		if got := domain.Unwanted(workload); got != test.want {
			t.Errorf("%s: unwanted %v", name, got)
		}
	}
}

// A lost workload keeps its state until it's released, and one that's abandoned
// with its worker has no deletion out.
func TestLostAndAbandoned(t *testing.T) {
	t.Parallel()

	var workload workloads.WorkloadRecord

	workload.State, workload.EndedAt = workloads.WorkloadLost, time.Unix(1, 0)

	asked, changed := domain.RequestDeletion(workload, time.Unix(2, 0))
	if !changed || asked.State != workloads.WorkloadLost {
		t.Errorf("asked: %v, %s", changed, asked.State)
	}

	asked.DeletionWorkerID, asked.DeletionControl = "w", 3

	gone := domain.Abandon(asked, time.Unix(3, 0))
	if gone.State != workloads.WorkloadTerminated || gone.DeletionWorkerID != "" ||
		gone.DeletionControl != 0 || !gone.EndedAt.Equal(time.Unix(1, 0)) ||
		!gone.TerminatedAt.Equal(time.Unix(3, 0)) {
		t.Errorf("abandoned: %+v", gone)
	}

	if _, changed := domain.RequestDeletion(gone, time.Unix(4, 0)); changed {
		t.Error("a deleted workload changed")
	}

	if _, changed := domain.Release(gone, "w", "", time.Unix(4, 0)); changed {
		t.Error("a deleted workload got another deletion")
	}
}
