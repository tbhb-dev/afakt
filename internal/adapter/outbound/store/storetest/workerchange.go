// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"maps"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// WorkerChanges checks what people change on a worker, over two independent
// connections. It leaves the table empty.
func WorkerChanges(t *testing.T, first, second records.Store, database *sql.DB) {
	t.Helper()

	ctx := t.Context()
	execute(t, database, "DELETE FROM workers")

	report := sample(workerPrefix+"1", "studio")
	must(t, first.SaveWorkerReport(ctx, report))

	const changedOnce = 2

	labels := map[string]string{"network": "home", "room": ""}
	changed, err := first.SetWorkerLabels(ctx, report.ID, 1, labels)
	must(t, err)
	wantPeople(t, changed, changedOnce, labels)

	// A report between the change and the next read leaves what people set.
	report.Sequence++
	report.Version = "v0.2.0"
	must(t, second.SaveWorkerReport(ctx, report))

	read, err := second.ReadWorker(ctx, report.ID)
	must(t, err)
	wantPeople(t, read, changedOnce, labels)

	if read.Version != report.Version {
		t.Errorf("the report didn't arrive: %+v", read)
	}

	// An old revision and another ID change nothing.
	_, err = second.SetWorkerLabels(ctx, report.ID, 1, nil)
	wantError(t, err, worker.ErrStale)
	_, err = second.SetWorkerLabels(ctx, workerPrefix+"2", changedOnce, labels)
	wantError(t, err, worker.ErrStale)

	read, err = first.ReadWorker(ctx, report.ID)
	must(t, err)
	wantPeople(t, read, changedOnce, labels)

	cordonBeside(t, first, second, read, report)

	read, err = first.ReadWorker(ctx, report.ID)
	must(t, err)
	changesBeside(t, first, second, read)

	// A removed worker keeps its row as it was.
	read, err = first.ReadWorker(ctx, report.ID)
	must(t, err)
	must(t, first.RemoveWorker(ctx, report.ID, read.Revision))

	_, err = second.SetWorkerLabels(ctx, report.ID, read.Revision, nil)
	wantError(t, err, worker.ErrStale)
	_, err = second.SetWorkerUnschedulable(ctx, report.ID, read.Revision, true)
	wantError(t, err, worker.ErrStale)

	const kept = "SELECT 1 FROM workers WHERE revision=$1 AND removed_at IS NOT NULL"

	must(t, database.QueryRowContext(ctx, kept, read.Revision).Scan(new(int)))
	execute(t, database, "DELETE FROM workers")
}

// cordonBeside closes the worker and opens it, with a report in between. Neither
// touches what the other one wrote.
func cordonBeside(
	t *testing.T, first, second records.Store, seen worker.Record, report worker.Report,
) {
	t.Helper()

	ctx := t.Context()

	for _, closed := range []bool{true, false} {
		changed, err := first.SetWorkerUnschedulable(ctx, seen.ID, seen.Revision, closed)
		must(t, err)

		report.Sequence++
		must(t, second.SaveWorkerReport(ctx, report))

		read, err := second.ReadWorker(ctx, seen.ID)
		must(t, err)
		wantPeople(t, read, seen.Revision+1, seen.UserLabels)

		if changed.Unschedulable != closed || read.Unschedulable != closed {
			t.Errorf("closed %t: wrote %t, read %t", closed, changed.Unschedulable,
				read.Unschedulable)
		}

		_, err = second.SetWorkerUnschedulable(ctx, seen.ID, seen.Revision, !closed)
		wantError(t, err, worker.ErrStale)

		seen = read
	}
}

// changesBeside lets two people change the same revision at once. One of them wins.
func changesBeside(t *testing.T, first, second records.Store, seen worker.Record) {
	t.Helper()

	const rounds = 10

	ctx := t.Context()

	for range rounds {
		done := make(chan error, 1)
		left, right := map[string]string{"by": "left"}, map[string]string{"by": "right"}

		go func() {
			_, err := first.SetWorkerLabels(ctx, seen.ID, seen.Revision, left)
			done <- err
		}()

		_, err := second.SetWorkerLabels(ctx, seen.ID, seen.Revision, right)
		other := <-done
		won := right

		if other == nil {
			won, err, other = left, other, err
		}

		must(t, err)
		wantError(t, other, worker.ErrStale)

		read, err := first.ReadWorker(ctx, seen.ID)
		must(t, err)
		wantPeople(t, read, seen.Revision+1, won)

		seen = read
	}
}

func wantPeople(t *testing.T, got worker.Record, revision uint64, labels map[string]string) {
	t.Helper()

	if got.Revision != revision || !maps.Equal(got.UserLabels, labels) {
		t.Errorf(
			"got revision %d with %v, want %d with %v",
			got.Revision,
			got.UserLabels,
			revision,
			labels,
		)
	}
}
