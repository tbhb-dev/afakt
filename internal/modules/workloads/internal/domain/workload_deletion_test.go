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

// holdingWorker is the worker that claims the model's workload, and
// reservingWorker one that only has a reservation of it.
const (
	holdingWorker   = "worker"
	reservingWorker = "reserver"
)

// deletionModel is one workload, and what its worker has been told and has said.
type deletionModel struct {
	workload workloads.WorkloadRecord
	number   int64
	// claimed says that a worker has claimed it, so it may have files there.
	claimed bool
	// removed says that somebody has removed the holding worker, and confirmed
	// that the worker has said that the files are gone.
	removed, confirmed bool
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

	// The server takes no word from a removed worker anymore, so it asks for none.
	if m.removed && m.claimed {
		m.abandon()

		return
	}

	holder, reserver := "", ""
	if m.claimed {
		holder = holdingWorker
	} else if rapid.Bool().Draw(run, "a reservation") {
		reserver = reservingWorker
	}

	m.workload, _ = domain.RequestDeletion(m.workload, m.now())

	released, changed := domain.Release(m.workload, holder, reserver, m.now())
	if changed && released.DeletionWorkerID != "" {
		m.number++
		released.DeletionControl = m.number
	}

	m.workload = released
}

func (m *deletionModel) abandon() {
	m.workload, _ = domain.RequestDeletion(m.workload, m.now())
	m.workload = domain.Abandon(m.workload, m.now())
}

// remove is the removal of the holding worker, which abandons the wanted workload
// that it has claimed.
func (m *deletionModel) remove(*rapid.T) {
	m.removed = true

	if m.claimed && domain.Unwanted(m.workload) {
		m.abandon()
	}
}

func (m *deletionModel) claim(*rapid.T) {
	if m.removed || !domain.Claimable(m.workload) {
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
		WorkerID: rapid.SampledFrom([]string{holdingWorker, reservingWorker}).Draw(run, "from"),
		Number:   rapid.Int64Range(0, m.number+1).Draw(run, "number"),
		Run:      1, WorkloadID: "workload", Left: nil,
	}
	if rapid.Bool().Draw(run, "files left") {
		report.Left = &workloads.FilesLeft{Path: "/disk", Reason: "locked"}
	}

	if m.removed && report.WorkerID == holdingWorker {
		return // The server refuses it.
	}

	before := m.workload
	after, counts := domain.ConfirmDeletion(before, report, m.now())

	checkWord(run, report, before, after, counts)

	if counts && report.WorkerID == holdingWorker && report.Left == nil {
		m.confirmed = true
	}

	m.workload = after
}

// checkWord holds after each confirmation: only the current one counts, and files
// left are never a deletion.
func checkWord(
	run *rapid.T, report workloads.DeletionReport, before, after workloads.WorkloadRecord,
	counts bool,
) {
	current := report.WorkerID == before.DeletionWorkerID && report.Number == before.DeletionControl
	if counts != current {
		run.Fatalf("a confirmation counts: %v, and %v is out", counts, before.DeletionControl)
	}

	if report.Left != nil && before.State != workloads.WorkloadTerminated &&
		after.State == workloads.WorkloadTerminated {
		run.Fatalf("terminated with files left")
	}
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

	m.checkAbandoned(run)
}

// checkAbandoned holds after each step: a terminated workload names its holder
// exactly if nobody said that its files are gone.
func (m *deletionModel) checkAbandoned(run *rapid.T) {
	after, want := m.workload, ""
	if after.State == workloads.WorkloadTerminated && m.claimed && !m.confirmed {
		want = holdingWorker
	}

	if got := after.AbandonedBy(); got != want {
		run.Fatalf("abandoned by %q, want %q: %+v", got, want, after)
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
			model.request, model.release, model.claim, model.exit, model.confirm, model.remove,
		}

		for range rapid.IntRange(1, 25).Draw(run, "steps") {
			before := model.workload

			steps[rapid.IntRange(0, len(steps)-1).Draw(run, "step")](run)
			model.check(run, before)

			// Only the holder's word terminates what it holds, while it's there.
			if model.claimed && !model.removed && before.State != workloads.WorkloadTerminated &&
				model.workload.State == workloads.WorkloadTerminated &&
				before.DeletionWorkerID != holdingWorker {
				run.Fatalf("terminated without the word of its worker: %+v", before)
			}
		}
	})
}

// askedWorkload is a waiting workload that somebody has asked to delete.
func askedWorkload() workloads.WorkloadRecord {
	var waiting workloads.WorkloadRecord

	waiting.State = workloads.WorkloadWaiting
	asked, _ := domain.RequestDeletion(waiting, time.Unix(1, 0))

	return asked
}

// A repeated request keeps its first time, and one deletion is out at once. The
// fixed cases here and below reach what the property test reaches only by chance.
func TestAskedAndReleasedOnce(t *testing.T) {
	t.Parallel()

	asked := askedWorkload()
	if again, _ := domain.RequestDeletion(asked, time.Unix(2, 0)); again != asked {
		t.Errorf("asked again: %+v", again)
	}

	held, _ := domain.Release(asked, holdingWorker, "", time.Unix(2, 0))
	if _, changed := domain.Release(held, holdingWorker, "", time.Unix(3, 0)); changed {
		t.Error("a second deletion went out")
	}
}

// Only the word of the deletion's worker, with its number, counts. With files
// left, the workload stays as it was, so somebody can ask again. A reservation
// alone holds no files, so its workload is terminated whatever that worker says.
func TestConfirmDeletion(t *testing.T) {
	t.Parallel()

	asked, now := askedWorkload(), time.Unix(2, 0)
	held, _ := domain.Release(asked, holdingWorker, "", now)
	held.DeletionControl = 3
	reserved, _ := domain.Release(asked, "", reservingWorker, now)

	left := workloads.FilesLeft{Path: "/disk", Reason: "locked"}

	var none workloads.FilesLeft

	for name, test := range map[string]struct {
		workload workloads.WorkloadRecord
		from     string
		number   int64
		left     *workloads.FilesLeft
		counts   bool
		state    workloads.State
		kept     workloads.FilesLeft
	}{
		"another's": {held, "another", 3, nil, false, held.State, none},
		"old":       {held, holdingWorker, 2, nil, false, held.State, none},
		"removed":   {held, holdingWorker, 3, nil, true, workloads.WorkloadTerminated, none},
		"left":      {held, holdingWorker, 3, &left, true, held.State, left},
		"no holder": {reserved, reservingWorker, 0, &left, true, workloads.WorkloadTerminated, none},
	} {
		report := workloads.DeletionReport{
			WorkerID: test.from, Number: test.number, Run: 1, WorkloadID: "workload",
			Left: test.left,
		}

		after, counts := domain.ConfirmDeletion(test.workload, report, now)
		if counts != test.counts || after.State != test.state || after.FilesLeft != test.kept {
			t.Errorf("%s: %v, %+v", name, counts, after)
		}
	}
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

// One that's abandoned by the worker that had claimed it names that worker.
func TestAbandonedByHolder(t *testing.T) {
	t.Parallel()

	asked := askedWorkload()
	asked.WorkerID, asked.DeletionWorkerID, asked.DeletionControl = "w", "w", 3

	held := domain.Abandon(asked, time.Unix(3, 0))
	if held.DeletionWorkerID != "w" || held.DeletionControl != 0 || held.AbandonedBy() != "w" {
		t.Errorf("abandoned by its holder: %+v", held)
	}
}
