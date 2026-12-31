// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

func (srv *server) terminate(t *testing.T, workloadID string) workloads.Workload {
	t.Helper()

	answer, err := srv.people.TerminateWorkloadWithResponse(t.Context(), workloadID)
	if err != nil || answer.JSON200 == nil {
		panic(err)
	}

	return *answer.JSON200
}

func (srv *server) workload(t *testing.T, workloadID string) workloads.Workload {
	t.Helper()

	answer, err := srv.people.GetWorkloadWithResponse(t.Context(), workloadID)
	if err != nil || answer.JSON200 == nil {
		panic(err)
	}

	return *answer.JSON200
}

// deletions are those in the answer to a report.
func (srv *server) deletions(t *testing.T) []worker.WorkerDeletion {
	t.Helper()

	answer, err := srv.report(t.Context())
	if err != nil {
		panic(err)
	}

	if answer.JSON200.Deletions == nil {
		return nil
	}

	return *answer.JSON200.Deletions
}

// only is the one deletion in the answer to a report, which is of this workload.
func (srv *server) only(t *testing.T, id string) worker.WorkerDeletion {
	t.Helper()

	found := srv.deletions(t)
	if len(found) != 1 || found[0].Workload != id {
		t.Fatalf("deletions %+v for %s", found, id)

		return worker.WorkerDeletion{Workload: "", Number: 0} // For the nil analyzer.
	}

	return found[0]
}

func (srv *server) confirm(
	ctx context.Context, deletion worker.WorkerDeletion, run int, left *worker.WorkloadFilesLeft,
) error {
	_, err := srv.worker.ConfirmWorkloadDeletionWithResponse(ctx, deletion.Workload,
		worker.WorkloadDeletionReport{
			Id: workerID, Run: run, Number: deletion.Number, FilesLeft: left,
		})

	return err
}

func (srv *server) listed(t *testing.T) []string {
	t.Helper()

	answer, err := srv.people.ListWorkloadsWithResponse(t.Context(), nil)
	if err != nil || answer.JSON200 == nil {
		panic(err)
	}

	ids := make([]string, 0, len(answer.JSON200.Workloads))
	for _, item := range answer.JSON200.Workloads {
		ids = append(ids, item.Id)
	}

	if answer.JSON200.Total != len(ids) {
		t.Errorf("the total is %d for %v", answer.JSON200.Total, ids)
	}

	return ids
}

// A running workload gets no more claims or credentials from the request on. Its
// worker hears of the stop, and of the deletion once the instance has ended. Only
// that worker's word about that deletion terminates the workload.
func TestDeleteClaimed(t *testing.T) {
	t.Parallel()

	srv := start(t)
	workload, claim := srv.claimed(t)
	ctx := t.Context()

	if got := srv.terminate(t, workload.Id); got.State != workloads.WorkloadStateTerminating {
		t.Fatalf("asked to delete, the workload is %s", got.State)
	}

	_, err := srv.worker.ClaimInstanceWithResponse(ctx, workload.FirstInstanceID, claim)
	if code(err) != "" && code(err) != "ClaimNotAccepted" {
		t.Errorf("claim: %v", err)
	}

	_, err = srv.module.Claims().Credentials(ctx, domain.Claim{
		WorkerID: workerID, Run: 1, InstanceID: workload.FirstInstanceID,
		Reservation: int64(claim.Reservation),
	})
	if !errors.Is(err, domain.ErrClaimRefused) {
		t.Errorf("credentials after the request: %v", err)
	}

	answer, err := srv.report(ctx)
	if err != nil {
		panic(err)
	}

	stops := answer.JSON200.Stops
	if stops == nil || len(*stops) != 1 || answer.JSON200.Deletions != nil {
		t.Fatalf("answer of a running instance %+v", answer.JSON200)
	}

	srv.finish(t, workload.FirstInstanceID, claim)
	srv.confirmed(t, workload.Id)
}

// refusedWords takes the words about the first deletion that don't count.
func (srv *server) refusedWords(t *testing.T, workloadID string) worker.WorkerDeletion {
	t.Helper()

	ctx := t.Context()
	first := srv.only(t, workloadID)
	err := srv.confirm(ctx, first, 2, nil)

	if code(err) != "DeletionNotAccepted" {
		t.Errorf("confirmation of another run: %v", err)
	}

	other := first
	other.Number++

	err = srv.confirm(ctx, other, 1, nil)
	if err != nil {
		t.Errorf("confirmation of another deletion: %v", err)
	}

	if got := srv.workload(t, workloadID); got.State != workloads.WorkloadStateTerminating {
		t.Fatalf("without its worker's word, the workload is %s", got.State)
	}

	return first
}

// confirmed takes an ended workload that was asked about to Terminated.
func (srv *server) confirmed(t *testing.T, workloadID string) {
	t.Helper()

	first := srv.refusedWords(t, workloadID)
	srv.filesLeft(t, workloadID, first)
	srv.asksAgain(t, workloadID, first)
}

// filesLeft takes the workload through a deletion that leaves files, and one
// that doesn't.
func (srv *server) filesLeft(t *testing.T, workloadID string, first worker.WorkerDeletion) {
	t.Helper()

	ctx := t.Context()
	left := &worker.WorkloadFilesLeft{Path: "/w/disk", Reason: "permission denied"}

	err := srv.confirm(ctx, first, 1, left)
	if err != nil {
		panic(err)
	}

	got := srv.workload(t, workloadID)
	if got.State != workloads.WorkloadStateTerminating || got.FilesLeft == nil ||
		got.FilesLeft.Path != left.Path || got.FilesLeft.Reason != left.Reason {
		t.Fatalf("with files left, %+v", got)
	}

	if again := srv.deletions(t); len(again) != 0 {
		t.Fatalf("a confirmed deletion is still in the answer: %+v", again)
	}
}

// asksAgain deletes a workload whose first try left files, which then goes.
func (srv *server) asksAgain(t *testing.T, workloadID string, first worker.WorkerDeletion) {
	t.Helper()

	ctx := t.Context()

	if asked := srv.terminate(t, workloadID); asked.FilesLeft != nil {
		t.Errorf("asked again, the files of the last try are still there: %+v", asked)
	}

	second := srv.only(t, workloadID)
	if second.Number <= first.Number {
		t.Fatalf("the second try has number %d, the first %d", second.Number, first.Number)
	}

	// A late word about the first try says nothing about the second.
	err := srv.confirm(ctx, first, 1, nil)
	if err != nil {
		panic(err)
	}

	if got := srv.workload(t, workloadID); got.State != workloads.WorkloadStateTerminating {
		t.Fatalf("an old confirmation made the workload %s", got.State)
	}

	err = srv.confirm(ctx, second, 1, nil)
	if err != nil {
		panic(err)
	}

	if got := srv.workload(t, workloadID); got.State != workloads.WorkloadStateTerminated {
		t.Fatalf("with no file left, the workload is %s", got.State)
	}

	if ids := srv.listed(t); len(ids) != 0 {
		t.Errorf("the list has deleted workloads: %v", ids)
	}

	if got := srv.terminate(t, workloadID); got.State != workloads.WorkloadStateTerminated ||
		len(srv.deletions(t)) != 0 {
		t.Errorf("a second delete of a deleted workload changed it: %+v", got)
	}
}

// A workload that no worker has claimed is terminated at once. A worker with a
// reservation can have a folder, so it hears of the deletion too.
func TestDeleteUnclaimed(t *testing.T) {
	t.Parallel()

	srv := start(t)
	waiting := srv.create(t)

	if got := srv.terminate(t, waiting.Id); got.State != workloads.WorkloadStateTerminated {
		t.Fatalf("a workload without a worker is %s", got.State)
	}

	if found := srv.deletions(t); len(found) != 0 {
		t.Fatalf("a deletion for a workload that no worker had: %+v", found)
	}

	reserved := srv.create(t)
	claim := srv.offered(t, reserved)

	if got := srv.terminate(t, reserved.Id); got.State != workloads.WorkloadStateTerminated {
		t.Fatalf("a reserved workload is %s", got.State)
	}

	_, err := srv.worker.ClaimInstanceWithResponse(t.Context(), reserved.FirstInstanceID, claim)
	if view := srv.viewInstance(t, reserved); view.State != workloads.WorkloadInstanceStateEnded {
		t.Errorf("a claim after the request: %v, instance %s", err, view.State)
	}

	deletion := srv.only(t, reserved.Id)

	err = srv.confirm(t.Context(), deletion, 1, nil)
	if err != nil {
		panic(err)
	}

	if found := srv.deletions(t); len(found) != 0 {
		t.Errorf("confirmed, but still out: %+v", found)
	}

	_, err = srv.people.TerminateWorkloadWithResponse(t.Context(),
		"workload_01kc000000e008000000000009")
	if code(err) != "NotFound" {
		t.Errorf("unknown workload: %v", err)
	}

	err = srv.confirm(t.Context(), worker.WorkerDeletion{
		Workload: "workload_01kc000000e008000000000009", Number: 1,
	}, 1, nil)
	if code(err) != "NotFound" {
		t.Errorf("confirmation for an unknown workload: %v", err)
	}
}

// A workload that was created to be deleted gets its deletion when it ends,
// without anybody asking.
func TestDeleteWhenEnded(t *testing.T) {
	t.Parallel()

	srv := start(t)
	wanted := spec()
	wanted.DeleteWhenEnded = new(true)

	created, err := srv.people.CreateWorkloadWithResponse(t.Context(), wanted)
	if err != nil || created.JSON201 == nil {
		panic(err)
	}

	workload := created.JSON201
	claim := srv.offered(t, workload)
	srv.claim(t, workload.FirstInstanceID, claim)

	if found := srv.deletions(t); len(found) != 0 {
		t.Fatalf("a deletion of a running workload: %+v", found)
	}

	srv.finish(t, workload.FirstInstanceID, claim)

	if got := srv.workload(t, workload.Id); got.State != workloads.WorkloadStateTerminating {
		t.Fatalf("ended, the workload is %s", got.State)
	}

	err = srv.confirm(t.Context(), srv.only(t, workload.Id), 1, nil)
	if err != nil {
		panic(err)
	}

	if got := srv.workload(t, workload.Id); got.State != workloads.WorkloadStateTerminated {
		t.Fatalf("deleted, the workload is %s", got.State)
	}
}

// The removal of a worker leaves nobody to say what became of its files, so a
// workload that's to be deleted is terminated with it, also one that was lost. It
// names that worker, whose computer may still have them.
func TestDeleteRemovedWorker(t *testing.T) {
	t.Parallel()

	for name, askFirst := range map[string]bool{"asked before": true, "asked after": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			deleteOfRemoved(t, askFirst)
		})
	}
}

func deleteOfRemoved(t *testing.T, askFirst bool) {
	t.Helper()

	srv := start(t)
	workload, _ := srv.claimed(t)

	if askFirst {
		srv.terminate(t, workload.Id)
	}

	srv.removeWorker(t)

	if !askFirst {
		if got := srv.workload(t, workload.Id); got.State != workloads.WorkloadStateLost {
			t.Fatalf("with its worker removed, the workload is %s", got.State)
		}

		srv.terminate(t, workload.Id)
	}

	for _, got := range []workloads.Workload{
		srv.workload(t, workload.Id), srv.terminate(t, workload.Id),
	} {
		if got.State != workloads.WorkloadStateTerminated || got.UnconfirmedWorkerID == nil ||
			*got.UnconfirmedWorkerID != workerID {
			t.Errorf("without its worker's word, the workload is %+v", got)
		}
	}
}

// A workload whose worker said that its files are gone names nobody, also after
// the removal of that worker. Neither does one that no worker had claimed.
func TestDeleteBeforeRemoval(t *testing.T) {
	t.Parallel()

	srv := start(t)
	confirmed, claim := srv.claimed(t)
	srv.terminate(t, confirmed.Id)
	srv.finish(t, confirmed.FirstInstanceID, claim)

	err := srv.confirm(t.Context(), srv.only(t, confirmed.Id), 1, nil)
	if err != nil {
		panic(err)
	}

	reserved := srv.create(t)
	srv.offered(t, reserved)
	srv.removeWorker(t)

	for _, id := range []string{confirmed.Id, reserved.Id} {
		got := srv.terminate(t, id)
		if got.State != workloads.WorkloadStateTerminated || got.UnconfirmedWorkerID != nil {
			t.Errorf("deleted with nothing to confirm: %+v", got)
		}
	}
}

func (srv *server) removeWorker(t *testing.T) {
	t.Helper()

	current, err := srv.module.Directory().Get(t.Context(), workerID)
	if err != nil {
		t.Fatal(err)
	}

	_, err = srv.module.Directory().
		Remove(t.Context(), current.Name, workerID, current.Revision, true)
	if err != nil {
		t.Fatal(err)
	}
}

// Liveness: a deletion reaches a worker whose report waits, without the ten
// seconds of the wait.
func TestDeleteWakesReport(t *testing.T) {
	t.Parallel()

	srv := start(t)
	workload, claim := srv.claimed(t)
	srv.finish(t, workload.FirstInstanceID, claim)

	answer, err := srv.report(t.Context())
	if err != nil {
		panic(err)
	}

	srv.control = answer.JSON200.Control

	ctx, cancel := context.WithTimeout(t.Context(), answerNow)
	defer cancel()

	answers := make(chan *worker.ReportWorkerResponse, 1)

	go func() {
		held, err := srv.report(ctx)
		if err != nil {
			t.Error(err)
		}

		answers <- held
	}()

	select {
	case early := <-answers:
		t.Fatalf("a report with nothing new wasn't held: %+v", early)
	case <-time.After(time.Second):
	}

	srv.terminate(t, workload.Id)

	held := <-answers
	if held == nil || held.JSON200 == nil || held.JSON200.Deletions == nil {
		t.Fatalf("the held report got %+v", held)
	}
}
