// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// reportNow saves one report of the worker w, and doesn't wait for its answer.
func reportNow(
	t *testing.T, store *memory, sequence int, starts ...workloads.StartReport,
) error {
	t.Helper()

	var report workloads.Report

	control := store.rows["w"].Control
	report.ID, report.Run, report.Sequence = "w", 2, sequence
	report.Complete, report.Control, report.Starts = true, &control, starts

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	_, err := reportService(store).Report(ctx, report)

	return err
}

func listing(started time.Time, progress *int64) workloads.StartReport {
	return workloads.StartReport{
		ID:          "s",
		Reservation: 1,
		Phase:       workloads.PhasePreparing,
		StartedAt:   started,
		Progress:    progress,
	}
}

// A report records the progress of a reserved start without a new revision.
func TestReportProgress(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		store := oneStart()
		progress := int64(7)

		err := reportNow(t, store, 2, listing(time.Time{}, &progress))
		got := store.start("s")

		if err != nil || got.ListedReservation != 1 || *got.Progress != 7 || got.Revision != 0 ||
			!got.ProgressedAt.Equal(time.Now()) {
			t.Errorf("%v, %+v", err, got)
		}
	})
}

// A report records the start of a claimed one's main process, and loses a claimed
// start that it leaves out. An old report says nothing.
func TestReportClaimed(t *testing.T) {
	t.Parallel()

	store := oneStart()

	_, err := claims(store).Claim(t.Context(), holder())
	if err != nil {
		t.Fatal(err)
	}

	started := time.Unix(5, 0)

	err = reportNow(t, store, 2, listing(started, nil))
	if err != nil || !store.start("s").StartedAt.Equal(started) {
		t.Errorf("%v, %+v", err, store.start("s").Start)
	}

	err = reportNow(t, store, 1)
	if err != nil || store.start("s").State != workloads.StartClaimed {
		t.Errorf("an old report: %v", err)
	}

	err = reportNow(t, store, 3)
	got := store.start("s")

	if err != nil || got.State != workloads.StartEnded || got.Outcome != workloads.OutcomeLost ||
		!got.OutputMissing {
		t.Errorf("%v, %+v", err, got.Start)
	}

	assertInOrder(t, store)
}

// Safety: a failed report writes nothing, and a removed worker stays removed.
func TestReportFails(t *testing.T) {
	t.Parallel()

	for _, fails := range []string{
		"LockOrRegisterWorker", "SaveWorker", "OpenStarts", callLockWorkload, callLockStart, callSaveStart,
	} {
		store := oneStart()

		_, err := claims(store).Claim(t.Context(), holder())
		if err != nil {
			t.Fatal(err)
		}

		store.fail = fails

		err = reportNow(t, store, 2)
		if !errors.Is(err, errDown) || store.start("s").State != workloads.StartClaimed ||
			store.rows["w"].Sequence != 1 {
			t.Errorf("failing %s: %v", fails, err)
		}
	}

	store := oneStart()
	store.fail = "SaveProgress"

	err := reportNow(t, store, 2, listing(time.Time{}, nil))
	if !errors.Is(err, errDown) {
		t.Errorf("failing SaveProgress: %v", err)
	}

	row := store.rows["w"]
	row.Removed = true
	store.rows["w"], store.fail = row, ""

	err = reportNow(t, store, 3)
	if !errors.Is(err, workloads.ErrRemoved) {
		t.Errorf("a removed worker: %v", err)
	}
}

// An answer to an older report than the saved one says that it's replaced, and
// one with an unknown start tells the worker to remove it.
func TestAnswer(t *testing.T) {
	t.Parallel()

	store := oneStart()
	service := reportService(store)

	var report workloads.Report

	report.ID, report.Run, report.Sequence = "w", 2, 1
	report.Starts = []workloads.StartReport{
		{
			ID:          "t",
			Reservation: 3,
			Phase:       workloads.PhaseRunning,
			StartedAt:   time.Time{},
			Progress:    nil,
		},
	}

	answer, err := service.Answer(t.Context(), report)
	if err != nil || len(answer.Stops) != 1 || !answer.Stops[0].Unknown ||
		answer.Stops[0].StartID != "t" {
		t.Errorf("got %+v, %v", answer, err)
	}

	report.Sequence = 0

	answer, err = service.Answer(t.Context(), report)
	if err != nil || !answer.Replaced || answer.Stops != nil {
		t.Errorf("an older report got %+v, %v", answer, err)
	}

	for _, fails := range []string{callLockWorker, "OpenStarts"} {
		store.fail, report.Sequence = fails, 1

		_, err = service.Answer(t.Context(), report)
		if !errors.Is(err, errDown) {
			t.Errorf("failing %s: %v", fails, err)
		}
	}
}

// A stop ends a start without a claim at once, and a failed one says why.
func TestStopStart(t *testing.T) {
	t.Parallel()

	store := oneStart()
	service := reportService(store)

	err := service.StopStart(t.Context(), projectID, "a", "s", workloads.Terminate, time.Second)
	got := store.start("s")

	if err != nil || got.State != workloads.StartEnded || got.Outcome != workloads.OutcomeStopped {
		t.Fatalf("%v, %+v", err, got.Start)
	}

	err = service.StopStart(t.Context(), projectID, "a", "s", workloads.Terminate, time.Second)
	if err != nil || store.start("s").Revision != got.Revision {
		t.Errorf("repeated: %v", err)
	}

	err = service.StopStart(t.Context(), otherName, "a", "s", workloads.Terminate, time.Second)
	if !errors.Is(err, workloads.ErrWorkloadNotFound) {
		t.Errorf("another project: %v", err)
	}

	for _, fails := range []string{"ReadStart", callLockWorker, callLockWorkload, callLockStart, callSaveStart} {
		store := oneStart()
		store.fail = fails

		err = reportService(
			store,
		).StopStart(t.Context(), projectID, "a", "s", workloads.Terminate, time.Second)
		if !errors.Is(err, errDown) || store.start("s").State != workloads.StartReserved {
			t.Errorf("failing %s: %v", fails, err)
		}
	}
}

// moved is a store whose start gets another worker before its locks are held.
type moved struct {
	*memory

	times int
}

func (m *moved) ReadStart(
	ctx context.Context, project, workload, id string,
) (workloads.Start, error) {
	start, err := m.memory.ReadStart(ctx, project, workload, id)
	if m.times > 0 {
		m.times--
		start.WorkerID = "x"
	}

	return start, err
}

// Liveness: a stop takes its locks again if the start got another worker meanwhile.
func TestStopStartMoved(t *testing.T) {
	t.Parallel()

	store := &moved{oneStart(), 2}

	err := reportService(
		store,
	).StopStart(t.Context(), projectID, "a", "s", workloads.Terminate, time.Second)
	if err != nil || store.times != 0 || store.start("s").State != workloads.StartEnded {
		t.Errorf("%v after %d more reads", err, store.times)
	}
}
