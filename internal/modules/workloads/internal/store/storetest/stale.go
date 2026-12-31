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

// preparing is the report's entry of a reserved instance with this progress.
func preparing(instance string, progress int64) workloads.InstanceReport {
	return workloads.InstanceReport{
		ID:          instance,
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
	must(t, l.records.WithdrawStale(ctx, now, time.Time{}))
}

func (l reservations) state(
	ctx context.Context,
	t *testing.T,
	instance string,
) workloads.InstanceState {
	t.Helper()

	return l.read(ctx, t, instance).State
}

// ago moves a time of an instance into the past.
func (l reservations) ago(
	ctx context.Context, t *testing.T, column, instance string, age time.Duration,
) {
	t.Helper()

	statements := map[string]string{
		"reserved_at":   "UPDATE workload_instances SET reserved_at=$2 WHERE id=$1",
		"progressed_at": "UPDATE workload_instances SET progressed_at=$2 WHERE id=$1",
	}

	_, err := l.database.ExecContext(ctx, statements[column], l.key("workload_instance", instance),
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
	checkUnlisted(t, fixture)
}

// Silence takes back a reservation and counts nothing against the instance. A
// claimed instance keeps its room however long its worker is silent.
func checkSilence(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	claimed := fixture.reserved(ctx, t, mine)
	claimWith(t, fixture.records, mine.claim(claimed))
	instance := fixture.reserved(ctx, t, mine)

	const soon = 20 * time.Second

	fixture.sweep(ctx, t, soon)

	if got := fixture.state(ctx, t, instance); got != workloads.InstanceReserved {
		t.Fatalf("after 20 seconds: %s", got)
	}

	// A server that was down for an hour gives each worker time to report.
	later := time.Now().Add(time.Hour)
	must(t, fixture.records.WithdrawStale(ctx, later, later))

	if got := fixture.state(ctx, t, instance); got != workloads.InstanceReserved {
		t.Errorf("right after a restart: %s", got)
	}

	fixture.sweep(ctx, t, time.Hour)
	got := fixture.read(ctx, t, instance)

	if got.State != workloads.InstanceWithdrawn || got.Refusals != 0 || !got.RetryAfter.IsZero() ||
		got.RefusalReason != "" {
		t.Errorf("after silence: %+v", got)
	}

	if state := fixture.state(ctx, t, claimed); state != workloads.InstanceClaimed {
		t.Errorf("silence ended a claimed instance: %s", state)
	}

	checkStoppedPreparation(t, fixture, mine, instance)
	fixture.force(ctx, t, mine)
}

// The next answer tells the worker to stop the preparation of a withdrawn instance.
func checkStoppedPreparation(
	t *testing.T, fixture reservations, mine *testWorker, instance string,
) {
	t.Helper()

	ctx := t.Context()
	report := mine.next(preparing(instance, 1))
	must(t, fixture.records.SaveWorkerReport(ctx, report))

	answer, err := fixture.records.ReportAnswer(ctx, report)
	must(t, err)

	if len(answer.Stops) != 1 || answer.Stops[0].InstanceID != instance ||
		!answer.Stops[0].Unknown {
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
	instance := fixture.reserved(ctx, t, mine)
	fixture.send(ctx, t, mine, preparing(instance, 1))

	// A count of bytes doesn't fit 32 bits.
	const long, more = 3 * time.Minute, int64(1) << 33

	for _, progress := range []int64{2, more} {
		fixture.ago(ctx, t, "progressed_at", instance, long)
		fixture.send(ctx, t, mine, preparing(instance, progress))
		fixture.sweep(ctx, t, 0)

		if got := fixture.state(ctx, t, instance); got != workloads.InstanceReserved {
			t.Fatalf("a preparation at %d: %s", progress, got)
		}
	}

	// The repeated number comes last, so that nothing hides what it does.
	for _, again := range []int64{2, more} {
		fixture.ago(ctx, t, "progressed_at", instance, long)
		fixture.send(ctx, t, mine, preparing(instance, again))
	}

	fixture.sweep(ctx, t, 0)

	for _, id := range []string{instance} {
		got := fixture.read(ctx, t, id)
		if got.State != workloads.InstanceWithdrawn || got.Refusals != 1 ||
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
	instance := fixture.reserved(ctx, t, mine)
	now := time.Now().Add(time.Hour)

	transaction, err := fixture.database.BeginTx(ctx, nil)
	must(t, err)

	defer func() { _ = transaction.Rollback() }()

	_, err = transaction.ExecContext(ctx, "UPDATE workers SET reported_at=$2 WHERE id=$1",
		mine.key, fixture.instant(now))
	must(t, err)

	_, err = transaction.ExecContext(
		ctx,
		"UPDATE workload_instances SET reserved_at=$2 WHERE id=$1",
		fixture.key("workload_instance", instance),
		fixture.instant(now),
	)
	must(t, err)

	done := make(chan error, 1)

	go func() { done <- fixture.second.WithdrawStale(ctx, now, time.Time{}) }()

	<-time.After(reach)
	must(t, transaction.Commit())
	must(t, <-done)

	if got := fixture.state(ctx, t, instance); got != workloads.InstanceReserved {
		t.Errorf("the job missed a report: %s", got)
	}

	fixture.force(ctx, t, mine)
}

// A claim that arrives while the job looks keeps its room: the job reads the
// instance again under its locks before counting a failure.
func checkClaimBesideSweep(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.reserved(ctx, t, mine)
	later := time.Now().Add(time.Hour)

	transaction, err := fixture.database.BeginTx(ctx, nil)
	must(t, err)

	defer func() { _ = transaction.Rollback() }()

	// The worker reports, so that only the state of the instance protects it.
	_, err = transaction.ExecContext(ctx,
		"UPDATE workers SET control_no=1, reported_at=$2 WHERE id=$1", mine.key,
		fixture.instant(later))
	must(t, err)

	done := make(chan error, 1)

	go func() { done <- fixture.second.WithdrawStale(ctx, later, time.Time{}) }()

	<-time.After(reach)

	_, err = transaction.ExecContext(ctx, claimInstance, mine.key, claimNumber,
		fixture.key("workload_instance", instance))
	must(t, err)
	must(t, transaction.Commit())
	must(t, <-done)

	got := fixture.read(ctx, t, instance)

	if got.State != workloads.InstanceClaimed || got.Refusals != 0 {
		t.Errorf("the job took a claimed instance: %+v", got)
	}

	fixture.force(ctx, t, mine)
}

// A report takes the locks of its instances' workloads in the order of their IDs,
// whatever the order of its entries, and also for the ones that it leaves out.
// Only SQLite can record the order of the writes, which follow the locks.
func checkLockOrder(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()

	if probe := instancePrefix + "1"; fixture.key("workload_instance", probe) != probe {
		return
	}

	mine := fixture.worker(t)

	instances := []string{
		fixture.instance(ctx, t),
		fixture.instance(ctx, t),
		fixture.instance(ctx, t),
	}

	// The report lists the first claim and the preparation, and leaves the
	// middle claim out.
	slices.SortFunc(instances, func(a, b string) int {
		return strings.Compare(fixture.parents[a], fixture.parents[b])
	})
	fixture.reserve(ctx, t, instances[0], mine, claimNumber)
	claimWith(t, fixture.records, mine.claim(instances[0]))
	fixture.reserve(ctx, t, instances[1], mine, claimNumber)
	receipt := claimWith(t, fixture.records, mine.claim(instances[1])).Receipt
	fixture.reserve(ctx, t, instances[2], mine, claimNumber)

	execute(t, fixture.database, "CREATE TABLE written (number INTEGER PRIMARY KEY, id TEXT)")
	execute(t, fixture.database, `CREATE TRIGGER note AFTER UPDATE OF progressed_at, ended_at
		ON workload_instances BEGIN INSERT INTO written (id) VALUES (NEW.workload_id); END`)
	t.Cleanup(func() {
		_, err := fixture.database.ExecContext(context.Background(), "DROP TRIGGER note")
		must(t, err)
	})

	mine.report.Control, mine.report.Complete = &receipt.Control, true
	fixture.send(ctx, t, mine, preparing(instances[2], 1),
		running(instances[0], workloads.PhaseRunning, time.Now()))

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
		fixture.parents[instances[0]], fixture.parents[instances[1]], fixture.parents[instances[2]],
	}
	if !slices.Equal(written, want) {
		t.Errorf("wrote the workloads %v, want %v", written, want)
	}
}

// An unlisted reservation is withdrawn after the preparation limit, even
// when the worker continues reporting.
func checkUnlisted(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.reserved(ctx, t, mine)
	fixture.ago(ctx, t, "reserved_at", instance, workloads.PrepareLimit+time.Second)

	fixture.sweep(ctx, t, 0)

	got := fixture.read(ctx, t, instance)
	if got.State != workloads.InstanceWithdrawn || got.Refusals != 1 ||
		got.RefusalReason != domain.NoProgress || !near(got.RetryAfter, time.Minute) {
		t.Fatalf("an unlisted reservation: %+v", got)
	}

	fixture.force(ctx, t, mine)
}
