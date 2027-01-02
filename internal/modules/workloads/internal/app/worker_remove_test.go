// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit/audittest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// table has one worker until somebody removes it.
type table struct {
	*memory

	row     workloads.WorkerRecord
	gone    bool
	fails   error  // Of the removal.
	between func() // Somebody else, after the first read.
	writes  int    // Changes of what people set.
}

func (t *table) ReadWorker(_ context.Context, ref string) (workloads.WorkerRecord, error) {
	row, gone := t.row, t.gone
	if t.between != nil {
		t.between()
		t.between = nil
	}

	if gone || (ref != row.ID && ref != row.Name) {
		return workloads.WorkerRecord{}, workloads.ErrWorkerNotFound
	}

	return row, nil
}

func (t *table) ListWorkers(context.Context) ([]workloads.WorkerRecord, error) { return nil, nil }

func (t *table) LockWorkerRevision(_ context.Context, id string, revision uint64) error {
	return t.check(id, revision)
}

func (t *table) TouchedWorkloads(context.Context, string) ([]string, error) { return nil, nil }

func (t *table) MarkWorkerRemoved(context.Context, string, time.Time) error {
	t.gone = true

	return nil
}

func (t *table) HeldWorkloads(context.Context, string) (workloads.Held, error) {
	var none workloads.Held

	return none, nil
}

func (t *table) SetWorkerLabels(
	_ context.Context, id string, revision uint64, labels map[string]string,
) (workloads.WorkerRecord, error) {
	err := t.write(id, revision)
	if err != nil {
		return workloads.WorkerRecord{}, err
	}

	t.row.UserLabels = labels

	return t.row, nil
}

func (t *table) SetWorkerUnschedulable(
	_ context.Context, id string, revision uint64, unschedulable bool,
) (workloads.WorkerRecord, error) {
	err := t.write(id, revision)
	if err != nil {
		return workloads.WorkerRecord{}, err
	}

	t.row.Unschedulable = unschedulable

	return t.row, nil
}

// check refuses what isn't the worker at this revision.
func (t *table) check(id string, revision uint64) error {
	if t.fails != nil {
		return t.fails
	}

	if t.gone || id != t.row.ID || revision != t.row.Revision {
		return workloads.ErrStale
	}

	return nil
}

// write runs what every change of the worker does before it writes.
func (t *table) write(id string, revision uint64) error {
	err := t.check(id, revision)
	if err != nil {
		return err
	}

	t.writes++
	t.row.Revision++

	return nil
}

func oneWorker() *table {
	rows := new(table)
	rows.memory = newMemory()
	rows.row.ID, rows.row.Name, rows.row.Revision = "a", studio, 1

	return rows
}

const removedMeanwhile = "removed since the read"

// Safety: only the worker with this ID at this revision goes away.
func TestRemoveRefused(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, ref, id string
		revision      uint64
		change        func(*table)
		want          error
	}{
		{unknownRef, "attic", "a", 1, nil, workloads.ErrWorkerNotFound},
		{"another ID under the name", studio, "b", 1, nil, workloads.ErrStale},
		{"an old revision", studio, "a", 2, nil, workloads.ErrStale},
		{"removed", "a", "a", 1, func(rows *table) { rows.gone = true }, workloads.ErrWorkerNotFound},
		{"changed since the read", "a", "a", 1, func(rows *table) {
			rows.between = func() { rows.row.Revision = 2 }
		}, workloads.ErrStale},
		{removedMeanwhile, "a", "a", 1, func(rows *table) {
			rows.between = func() { rows.gone = true }
		}, workloads.ErrWorkerNotFound},
		{"the database fails", "a", "a", 1, func(rows *table) {
			rows.fails = io.ErrClosedPipe
		}, io.ErrClosedPipe},
	} {
		rows := oneWorker()
		if test.change != nil {
			test.change(rows)
		}

		directory := app.NewDirectory(removing(rows), "dev", reportService(rows))
		already := rows.gone

		_, err := directory.Remove(t.Context(), test.ref, test.id, test.revision, false)
		if !errors.Is(err, test.want) ||
			(rows.gone != already && test.name != removedMeanwhile) {
			t.Errorf("%s: %v, removed %t", test.name, err, rows.gone)
		}
	}
}

// report sends one report of the worker with this ID, and returns its wait.
func report(t *testing.T, service *app.ReportService, id string, sequence int) func() bool {
	t.Helper()

	var sent workloads.Report

	sent.ID, sent.Run, sent.Sequence = id, 1, sequence

	// In a bubble, an hour passes once nothing else can happen.
	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	t.Cleanup(cancel)

	wait, err := service.Report(ctx, sent)
	if err != nil {
		t.Fatal(err)
	}

	return wait
}

// startWait starts to wait, and returns what gets the wait's answer.
func startWait(wait func() bool) <-chan bool {
	ended := make(chan bool, 1)

	go func() { ended <- wait() }()

	synctest.Wait()

	return ended
}

// Liveness: an open report ends at once when somebody removes its worker. That's also so
// for a report that was saved before the removal and starts to wait after it.
func TestRemoveEndsReports(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		rows := oneWorker()
		rows.addWorker("a", 0)
		rows.addWorker("b", 0)

		service := reportService(rows)
		directory := app.NewDirectory(removing(rows), "dev", service)
		open, other := report(t, service, "a", 1), report(t, service, "b", 1)
		late := report(t, service, "a", 2)
		start := time.Now()
		ended := startWait(open)

		_, err := directory.Remove(t.Context(), studio, "a", 1, false)
		if err != nil {
			t.Fatal(err)
		}

		if removed := <-ended; !removed || !late() || time.Since(start) != 0 {
			t.Errorf("open ended with %t after %s", removed, time.Since(start))
		}

		unrelated := startWait(other)
		if len(unrelated) != 0 {
			t.Error("the removal ended another worker's report")
		}

		// A newer report of the other worker ends its wait, without a removal.
		newest := startWait(report(t, service, "b", 2))
		if <-unrelated {
			t.Error("another worker's report says removed")
		}

		<-newest
	})
}

// removing is what a directory that removes workers needs.
func removing(rows *table) app.Deps {
	var deps app.Deps

	deps.Store, deps.Audit = rows, new(audittest.Logger)

	return deps
}
