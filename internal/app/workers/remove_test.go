// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/workers"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// table has one worker until somebody removes it.
type table struct {
	store

	row     worker.Record
	gone    bool
	fails   error  // Of the removal.
	between func() // Somebody else, after the first read.
	writes  int    // Changes of what people set.
}

func (t *table) ReadWorker(_ context.Context, ref string) (worker.Record, error) {
	row, gone := t.row, t.gone
	if t.between != nil {
		t.between()
		t.between = nil
	}

	if gone || (ref != row.ID && ref != row.Name) {
		return worker.Record{}, worker.ErrNotFound
	}

	return row, nil
}

func (t *table) ListWorkers(context.Context) ([]worker.Record, error) { return nil, nil }

func (t *table) RemoveWorker(
	_ context.Context, identifier string, revision uint64, _ bool,
) (worker.Held, error) {
	var none worker.Held

	if t.fails != nil {
		return none, t.fails
	}

	if t.gone || identifier != t.row.ID || revision != t.row.Revision {
		return none, worker.ErrStale
	}

	t.gone = true

	return none, nil
}

func (t *table) HeldWorkloads(context.Context, string) (worker.Held, error) {
	var none worker.Held

	return none, nil
}

func (t *table) SetWorkerLabels(
	_ context.Context, id string, revision uint64, labels map[string]string,
) (worker.Record, error) {
	err := t.write(id, revision)
	if err != nil {
		return worker.Record{}, err
	}

	t.row.UserLabels = labels

	return t.row, nil
}

func (t *table) SetWorkerUnschedulable(
	_ context.Context, id string, revision uint64, unschedulable bool,
) (worker.Record, error) {
	err := t.write(id, revision)
	if err != nil {
		return worker.Record{}, err
	}

	t.row.Unschedulable = unschedulable

	return t.row, nil
}

// write runs what every change of the worker does before it writes.
func (t *table) write(id string, revision uint64) error {
	if t.fails != nil {
		return t.fails
	}

	if t.gone || id != t.row.ID || revision != t.row.Revision {
		return worker.ErrStale
	}

	t.writes++
	t.row.Revision++

	return nil
}

func oneWorker() *table {
	rows := new(table)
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
		{"unknown", "attic", "a", 1, nil, worker.ErrNotFound},
		{"another ID under the name", studio, "b", 1, nil, worker.ErrStale},
		{"an old revision", studio, "a", 2, nil, worker.ErrStale},
		{"removed", "a", "a", 1, func(rows *table) { rows.gone = true }, worker.ErrNotFound},
		{"changed since the read", "a", "a", 1, func(rows *table) {
			rows.between = func() { rows.row.Revision = 2 }
		}, worker.ErrStale},
		{removedMeanwhile, "a", "a", 1, func(rows *table) {
			rows.between = func() { rows.gone = true }
		}, worker.ErrNotFound},
		{"the database fails", "a", "a", 1, func(rows *table) {
			rows.fails = io.ErrClosedPipe
		}, io.ErrClosedPipe},
	} {
		rows := oneWorker()
		if test.change != nil {
			test.change(rows)
		}

		directory := workers.NewDirectory(rows, "dev", workers.New(rows))
		already := rows.gone

		_, err := directory.Remove(t.Context(), test.ref, test.id, test.revision, false)
		if !errors.Is(err, test.want) ||
			(rows.gone != already && test.name != removedMeanwhile) {
			t.Errorf("%s: %v, removed %t", test.name, err, rows.gone)
		}
	}
}

// report sends one report of the worker with this ID, and returns its wait.
func report(t *testing.T, service *workers.Service, id string, sequence int) func() bool {
	t.Helper()

	var sent worker.Report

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
		service := workers.New(rows)
		directory := workers.NewDirectory(rows, "dev", service)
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
