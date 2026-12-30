// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// WorkerRemoval checks both orders of a report beside a removal, over two independent
// connections. It leaves the table empty.
func WorkerRemoval(t *testing.T, first, second records.Store, database *sql.DB) {
	t.Helper()

	ctx := t.Context()
	execute(t, database, "DELETE FROM workers")

	report := sample(workerPrefix+"1", "studio")
	must(t, first.SaveWorkerReport(ctx, report))

	// Only this ID at this revision goes away, and only once.
	const later = 2

	wantError(t, removeWorker(t, second, report.ID, later), worker.ErrStale)
	wantError(t, removeWorker(t, second, workerPrefix+"2", 1), worker.ErrStale)
	must(t, removeWorker(t, second, report.ID, 1))
	wantError(t, removeWorker(t, second, report.ID, 1), worker.ErrStale)

	// The name is free at once, and no report of the removed ID takes it back.
	other := sample(workerPrefix+"2", "studio")
	must(t, first.SaveWorkerReport(ctx, other))

	report.Sequence++
	wantError(t, first.SaveWorkerReport(ctx, report), worker.ErrRemoved)

	report.Name = "attic"
	wantError(t, first.SaveWorkerReport(ctx, report), worker.ErrRemoved)

	execute(t, database, "DELETE FROM workers")
	beside(t, first, second, database)
	execute(t, database, "DELETE FROM workers")
}

// removeWorker removes a worker without force.
func removeWorker(t *testing.T, store records.Store, id string, revision uint64) error {
	t.Helper()

	_, err := store.RemoveWorker(t.Context(), id, revision, false)

	return errors.Join(err)
}

// beside runs a removal and a report at once, many times. Whichever comes first, the
// worker stays removed.
func beside(t *testing.T, first, second records.Store, database *sql.DB) {
	t.Helper()

	const rounds = 20

	ctx := t.Context()

	for range rounds {
		execute(t, database, "DELETE FROM workers")

		report := sample(workerPrefix+"1", "studio")
		must(t, first.SaveWorkerReport(ctx, report))

		report.Sequence++
		done := make(chan error, 1)

		go func() { done <- first.SaveWorkerReport(ctx, report) }()

		must(t, removeWorker(t, second, report.ID, 1))

		err := <-done
		if err != nil && !errors.Is(err, worker.ErrRemoved) {
			t.Fatal(err)
		}

		_, err = second.ReadWorker(ctx, report.ID)
		wantError(t, err, worker.ErrNotFound)
	}
}

// WorkerRemovalOrders holds the row in a transaction of its own, so that each order of a
// report and a removal happens: the second one starts while the first is still open.
func WorkerRemovalOrders(t *testing.T, first records.Store, database *sql.DB) {
	t.Helper()

	const (
		// Long enough for the second one to reach the row.
		reach  = 200 * time.Millisecond
		remove = "UPDATE workers SET removed_at=reported_at"
		touch  = "UPDATE workers SET report_sequence=report_sequence+1"
	)

	ctx := t.Context()
	report := sample(workerPrefix+"1", "studio")

	during := func(held string, second func() error) error {
		t.Helper()

		_, err := database.ExecContext(ctx, "DELETE FROM workers")
		must(t, err)
		must(t, first.SaveWorkerReport(ctx, report))

		transaction, err := database.BeginTx(ctx, nil)
		must(t, err)

		defer func() { _ = transaction.Rollback() }()

		_, err = transaction.ExecContext(ctx, held)
		must(t, err)

		done := make(chan error, 1)

		go func() { done <- second() }()

		<-time.After(reach)
		must(t, transaction.Commit())

		return <-done
	}

	later := report
	later.Sequence += 2

	// The removal is first: the report that waited for it learns of it.
	wantError(t, during(remove, func() error {
		return first.SaveWorkerReport(ctx, later)
	}), worker.ErrRemoved)

	// The report is first: the removal that waited for it still removes the worker.
	must(t, during(touch, func() error { return removeWorker(t, first, report.ID, 1) }))

	_, err := first.ReadWorker(ctx, report.ID)
	wantError(t, err, worker.ErrNotFound)
	execute(t, database, "DELETE FROM workers")
}
