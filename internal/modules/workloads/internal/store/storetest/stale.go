// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// preparing is the report's entry of a reserved start with this progress.
func preparing(start string, progress int64) workloads.StartReport {
	return workloads.StartReport{
		ID:          start,
		Reservation: claimNumber,
		Phase:       workloads.PhasePreparing,
		StartedAt:   time.Time{},
		Progress:    &progress,
	}
}

// sweep looks at the reservations as a job does this far from now, for a server
// that has watched since long before.
func (l reservations) sweep(ctx context.Context, t *testing.T, ahead time.Duration) {
	t.Helper()

	now := time.Now().Add(ahead)
	must(t, l.records.WithdrawStale(ctx, now, time.Time{}, time.Unix(0, 0)))
}

func (l reservations) state(ctx context.Context, t *testing.T, start string) workloads.StartState {
	t.Helper()

	return l.read(ctx, t, start).State
}

// ago moves a time of a start into the past.
func (l reservations) ago(
	ctx context.Context, t *testing.T, column, start string, age time.Duration,
) {
	t.Helper()

	statements := map[string]string{
		"reserved_at":   "UPDATE workload_starts SET reserved_at=$2 WHERE id=$1",
		"progressed_at": "UPDATE workload_starts SET progressed_at=$2 WHERE id=$1",
	}

	_, err := l.database.ExecContext(ctx, statements[column], l.key("workload_start", start),
		l.instant(time.Now().Add(-age)))
	must(t, err)
}

func checkStale(t *testing.T, fixture reservations) {
	t.Helper()

	// Each check removes its workers with force, so that no later look finds
	// their reservations.
	checkSilence(t, fixture)
	checkProgress(t, fixture)
	checkReportBesideSweep(t, fixture)
	checkClaimBesideSweep(t, fixture)
	checkLockOrder(t, fixture)
	checkNotPolling(t, fixture)
}

// Silence takes back a reservation and counts nothing against the start. A
// claimed start keeps its room however long its worker is silent.
func checkSilence(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start, claimed := fixture.reserved(ctx, t, mine), fixture.reserved(ctx, t, mine)
	claimWith(t, fixture.records, mine.claim(claimed))

	const soon = 20 * time.Second

	fixture.sweep(ctx, t, soon)

	if got := fixture.state(ctx, t, start); got != workloads.StartReserved {
		t.Fatalf("after 20 seconds: %s", got)
	}

	// A server that was down for an hour gives each worker time to report.
	later := time.Now().Add(time.Hour)
	must(t, fixture.records.WithdrawStale(ctx, later, later, later))

	if got := fixture.state(ctx, t, start); got != workloads.StartReserved {
		t.Errorf("right after a restart: %s", got)
	}

	fixture.sweep(ctx, t, time.Hour)
	got := fixture.read(ctx, t, start)

	if got.State != workloads.StartWithdrawn || got.Refusals != 0 || !got.RetryAfter.IsZero() ||
		got.RefusalReason != "" {
		t.Errorf("after silence: %+v", got)
	}

	if state := fixture.state(ctx, t, claimed); state != workloads.StartClaimed {
		t.Errorf("silence ended a claimed start: %s", state)
	}

	checkStoppedPreparation(t, fixture, mine, start)
	fixture.force(ctx, t, mine)
}

// The next answer tells the worker to stop the preparation of a withdrawn start.
func checkStoppedPreparation(
	t *testing.T, fixture reservations, mine *testWorker, start string,
) {
	t.Helper()

	ctx := t.Context()
	report := mine.next(preparing(start, 1))
	must(t, fixture.records.SaveWorkerReport(ctx, report))

	answer, err := fixture.records.ReportAnswer(ctx, report)
	must(t, err)

	if len(answer.Stops) != 1 || answer.Stops[0].StartID != start || !answer.Stops[0].Unknown {
		t.Errorf("got the stops %+v", answer.Stops)
	}
}

// A preparation that gets further stays, however long it takes. A number that
// doesn't grow doesn't count, and two minutes without progress count as a
// failed try.
func checkProgress(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start := fixture.reserved(ctx, t, mine)
	// Entries come in the reverse order of the workloads.
	other := fixture.reserved(ctx, t, mine)
	fixture.send(ctx, t, mine, preparing(other, 1), preparing(start, 1))

	// A count of bytes doesn't fit 32 bits.
	const long, more = 3 * time.Minute, int64(1) << 33

	for _, progress := range []int64{2, more} {
		fixture.ago(ctx, t, "progressed_at", start, long)
		fixture.send(ctx, t, mine, preparing(other, 1), preparing(start, progress))
		fixture.sweep(ctx, t, 0)

		if got := fixture.state(ctx, t, start); got != workloads.StartReserved {
			t.Fatalf("a preparation at %d: %s", progress, got)
		}
	}

	// The repeated number comes last, so that nothing hides what it does.
	for _, again := range []int64{2, more} {
		fixture.ago(ctx, t, "progressed_at", start, long)
		fixture.send(ctx, t, mine, preparing(start, again))
	}

	fixture.sweep(ctx, t, 0)

	for _, id := range []string{start} {
		got := fixture.read(ctx, t, id)
		if got.State != workloads.StartWithdrawn || got.Refusals != 1 ||
			got.RefusalReason != domain.NoProgress || got.RefusedBy != mine.report.Name ||
			!near(got.RetryAfter, time.Minute) {
			t.Errorf("a preparation without progress: %+v", got)
		}
	}

	fixture.force(ctx, t, mine)
}

// A report that arrives while the job looks counts: the job reads again under
// the worker's lock.
func checkReportBesideSweep(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start := fixture.reserved(ctx, t, mine)
	now := time.Now().Add(time.Hour)

	transaction, err := fixture.database.BeginTx(ctx, nil)
	must(t, err)

	defer func() { _ = transaction.Rollback() }()

	_, err = transaction.ExecContext(ctx, "UPDATE workers SET reported_at=$2 WHERE id=$1",
		mine.key, fixture.instant(now))
	must(t, err)

	_, err = transaction.ExecContext(ctx, "UPDATE workload_starts SET reserved_at=$2 WHERE id=$1",
		fixture.key("workload_start", start), fixture.instant(now))
	must(t, err)

	done := make(chan error, 1)

	go func() { done <- fixture.second.WithdrawStale(ctx, now, time.Time{}, time.Unix(0, 0)) }()

	<-time.After(reach)
	must(t, transaction.Commit())
	must(t, <-done)

	if got := fixture.state(ctx, t, start); got != workloads.StartReserved {
		t.Errorf("the job missed a report: %s", got)
	}

	fixture.force(ctx, t, mine)
}

// A claim that arrives while the job looks keeps its room: the job reads the
// start again under its locks, and neither counts a failure nor marks the
// worker.
func checkClaimBesideSweep(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start := fixture.reserved(ctx, t, mine)
	later := time.Now().Add(time.Hour)

	transaction, err := fixture.database.BeginTx(ctx, nil)
	must(t, err)

	defer func() { _ = transaction.Rollback() }()

	// The worker reports, so that only the state of the start protects it.
	_, err = transaction.ExecContext(ctx,
		"UPDATE workers SET control_no=1, reported_at=$2 WHERE id=$1", mine.key,
		fixture.instant(later))
	must(t, err)

	done := make(chan error, 1)

	go func() { done <- fixture.second.WithdrawStale(ctx, later, time.Time{}, time.Unix(0, 0)) }()

	<-time.After(reach)

	_, err = transaction.ExecContext(ctx, claimStart, mine.key, claimNumber,
		fixture.key("workload_start", start))
	must(t, err)
	must(t, transaction.Commit())
	must(t, <-done)

	got := fixture.read(ctx, t, start)
	record, err := fixture.records.ReadWorker(ctx, mine.id)
	must(t, err)

	if got.State != workloads.StartClaimed || got.Refusals != 0 ||
		!record.NotPollingSince.IsZero() {
		t.Errorf("the job took a claimed start: %+v, marked at %s", got, record.NotPollingSince)
	}

	fixture.force(ctx, t, mine)
}

// A report takes the locks of its starts' workloads in the order of their IDs,
// whatever the order of its entries, and also for the ones that it leaves out.
// Only SQLite can record the order of the writes, which follow the locks.
func checkLockOrder(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()

	if probe := startPrefix + "1"; fixture.key("workload_start", probe) != probe {
		return
	}

	mine := fixture.worker(t)

	starts := []string{
		fixture.reserved(ctx, t, mine), fixture.reserved(ctx, t, mine),
		fixture.reserved(ctx, t, mine),
	}

	// The middle one is claimed, and the report leaves it out.
	slices.SortFunc(starts, func(a, b string) int {
		return strings.Compare(fixture.parents[a], fixture.parents[b])
	})
	receipt := claimWith(t, fixture.records, mine.claim(starts[1])).Receipt

	execute(t, fixture.database, "CREATE TABLE written (number INTEGER PRIMARY KEY, id TEXT)")
	execute(t, fixture.database, `CREATE TRIGGER note AFTER UPDATE OF progressed_at, ended_at
		ON workload_starts BEGIN INSERT INTO written (id) VALUES (NEW.workload_id); END`)
	t.Cleanup(func() {
		_, err := fixture.database.ExecContext(context.Background(), "DROP TRIGGER note")
		must(t, err)
	})

	mine.report.Control, mine.report.Complete = &receipt.Control, true
	fixture.send(ctx, t, mine, preparing(starts[2], 1), preparing(starts[0], 1))

	rows, err := fixture.database.QueryContext(ctx, "SELECT id FROM written ORDER BY number")
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	var written []string

	for rows.Next() {
		var id string

		must(t, rows.Scan(&id))
		written = append(written, id)
	}

	must(t, rows.Err())

	want := []string{
		fixture.parents[starts[0]], fixture.parents[starts[1]], fixture.parents[starts[2]],
	}
	if !slices.Equal(written, want) {
		t.Errorf("wrote the workloads %v, want %v", written, want)
	}
}

// A worker that reports and never lists a start loses the reservation and is
// marked, but only while Temporal answers. A report leaves the mark, and only
// the one from that time clears it.
func checkNotPolling(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start := fixture.reserved(ctx, t, mine)

	const long = 3 * time.Minute

	fixture.ago(ctx, t, "reserved_at", start, long)

	// While Temporal is away, and right after it's back.
	for _, answering := range []time.Time{{}, time.Now()} {
		must(t, fixture.records.WithdrawStale(ctx, time.Now(), time.Time{}, answering))

		if got := fixture.state(ctx, t, start); got != workloads.StartReserved {
			t.Fatalf("answering since %s: %s", answering, got)
		}
	}

	fixture.sweep(ctx, t, 0)

	got := fixture.read(ctx, t, start)
	record, err := fixture.records.ReadWorker(ctx, mine.id)
	must(t, err)

	since := record.NotPollingSince
	if got.State != workloads.StartWithdrawn || got.Refusals != 0 || since.IsZero() {
		t.Fatalf("got %+v, marked at %s", got, since)
	}

	checkMarkClears(t, fixture, mine, since)
	fixture.force(ctx, t, mine)
}

// A report leaves the mark, and only the one from its time clears it.
func checkMarkClears(t *testing.T, fixture reservations, mine *testWorker, since time.Time) {
	t.Helper()

	ctx := t.Context()
	fixture.send(ctx, t, mine)
	must(t, fixture.records.ClearNotPolling(ctx, mine.id, since.Add(-time.Second)))

	marked, err := fixture.second.NotPolling(ctx)
	must(t, err)

	if len(marked) != 1 || marked[0].ID != mine.id || !marked[0].Since.Equal(since) {
		t.Errorf("got %+v", marked)
	}

	must(t, fixture.records.ClearNotPolling(ctx, mine.id, since))

	marked, err = fixture.second.NotPolling(ctx)
	if err != nil || len(marked) != 0 {
		t.Errorf("after the clear: %+v, %v", marked, err)
	}
}
