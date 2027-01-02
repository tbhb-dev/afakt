// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// reservations is a database with workers and reserved instances, and a second
// connection to it, which stands for a server after a restart.
type reservations struct {
	*lifecycle

	second *Server
}

// Claims checks the claim of a reserved instance.
func Claims(t *testing.T, first, second *Server, database *sql.DB, postgres bool) {
	t.Helper()

	fixture := reservations{
		lifecycle: &lifecycle{newContentFixture(t, first, database, postgres)}, second: second,
	}

	checkReceipt(t, fixture)
	checkRepeatedClaim(t, fixture)
	checkRefusedClaims(t, fixture)
	checkClaimsAtOnce(t, fixture)
	checkClaimBeside(t, fixture)
	checkAnyClaimOrder(t, fixture)
	checkPreparation(t, fixture)
	checkRefusals(t, fixture)
	checkStale(t, fixture)
	checkLevelRecorded(t, fixture)
}

// checkLevelRecorded expects an instance to keep the isolation level that its worker
// had reported by the claim, whatever the worker reports and whatever is saved later.
func checkLevelRecorded(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.reserved(ctx, t, mine)
	report := func(level string) {
		mine.report.IsolationLevel = level
		mine.report.Sequence++
		must(t, fixture.records.SaveWorkerReport(ctx, mine.report))
	}
	expect := func() {
		var level string

		must(t, fixture.database.QueryRowContext(ctx,
			"SELECT coalesce(isolation_level, '') FROM workload_instances WHERE id=$1",
			fixture.key("workload_instance", instance)).Scan(&level))

		if level != workloads.HyperVGroup {
			t.Errorf("the instance has the level %q", level)
		}
	}

	report(workloads.HyperVGroup)
	claimWith(t, fixture.records, mine.claim(instance))
	expect()

	report("")

	_, err := fixture.stop(ctx, instance, time.Second)
	must(t, err)
	expect()
}

// reservationLimit is the active deadline of a reserved instance in these tests.
const reservationLimit = time.Hour

// reserve gives an instance to a worker as the scheduler will, with this number.
func (l *lifecycle) reserve(
	ctx context.Context, t *testing.T, instance string, member *testWorker, number int,
) {
	t.Helper()

	_, err := l.database.ExecContext(ctx, `UPDATE workload_instances SET state='reserved',
		worker_id=$2, reservation_no=$3, reserved_at=$4, active_deadline=$5 WHERE id=$1`,
		l.key("workload_instance", instance), member.key, number, l.instant(time.Now()),
		int64(reservationLimit))
	must(t, err)
}

// instant spells a time as the database stores it.
func (l *lifecycle) instant(when time.Time) string {
	return when.UTC().Format("2006-01-02T15:04:05.000000Z07:00")
}

// reserved adds an instance with a reservation of the worker.
func (l *lifecycle) reserved(ctx context.Context, t *testing.T, member *testWorker) string {
	t.Helper()

	instance := l.instance(ctx, t)
	l.reserve(ctx, t, instance, member, claimNumber)

	return instance
}

func claimWith(t *testing.T, store *Server, claim workloads.Claim) workloads.ClaimAnswer {
	t.Helper()

	answer, err := store.Claim(t.Context(), claim)
	must(t, err)

	return answer
}

func checkReceipt(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.reserved(ctx, t, mine)
	before := time.Now().Add(-time.Second)

	answer := claimWith(t, fixture.records, mine.claim(instance))
	receipt := answer.Receipt

	if answer.Ended != nil || receipt.Run != 1 || receipt.Control != 1 || receipt.Stopped ||
		receipt.ClaimedAt.Before(before) || receipt.ClaimedAt.After(time.Now().Add(time.Second)) ||
		!receipt.Deadline.Equal(receipt.ClaimedAt.Add(reservationLimit)) {
		t.Errorf("got %+v", answer)
	}

	checkClaimedRows(t, fixture, mine, instance, receipt)
}

// checkClaimedRows expects the instance and the workload as a claim leaves them.
func checkClaimedRows(
	t *testing.T,
	fixture reservations,
	mine *testWorker,
	instance string,
	receipt workloads.Receipt,
) {
	t.Helper()

	ctx := t.Context()

	got := fixture.read(ctx, t, instance)
	if got.State != workloads.InstanceClaimed || !got.ClaimedAt.Equal(receipt.ClaimedAt) {
		t.Errorf("the instance is %+v", got)
	}

	parent := fixture.readWorkload(ctx, t, fixture.parents[instance])
	if parent.State != workloads.WorkloadProvisioning || parent.WorkerID != mine.id ||
		!parent.FirstClaimedAt.Equal(receipt.ClaimedAt) {
		t.Errorf("the workload is %+v", parent)
	}

	// A report that repeats the claim's number and leaves the instance out loses it,
	// so the number is the one that reports cover.
	mine.report.Control, mine.report.Complete = &receipt.Control, true
	fixture.send(ctx, t, mine)

	if lost := fixture.read(ctx, t, instance); lost.Outcome != workloads.OutcomeLost {
		t.Errorf("a claimed instance that the report leaves out: %+v", lost)
	}
}

// A lost answer gets the same receipt, also from a server that started anew, and
// with the stop that has come since. A newer run gets it too once it has
// registered, and an older one nothing.
func checkRepeatedClaim(t *testing.T, fixture reservations) {
	t.Helper()

	var noReceipt workloads.Receipt

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.reserved(ctx, t, mine)
	claim := mine.claim(instance)
	first := claimWith(t, fixture.records, claim)

	_, err := fixture.stop(ctx, instance, time.Second)
	must(t, err)

	want := first
	want.Receipt.Stopped = true

	if again := claimWith(
		t,
		fixture.second,
		claim,
	); !reflect.DeepEqual(
		again.Receipt,
		want.Receipt,
	) {
		t.Errorf("got %+v, want %+v", again.Receipt, want.Receipt)
	}

	newer := claim
	newer.Run++

	_, err = fixture.second.Claim(ctx, newer)
	wantError(t, err, workloads.ErrClaimRefused)

	mine.report.Run++
	mine.report.Sequence = 1
	must(t, fixture.records.SaveWorkerReport(ctx, mine.report))

	if again := claimWith(
		t,
		fixture.second,
		newer,
	); !reflect.DeepEqual(
		again.Receipt,
		want.Receipt,
	) {
		t.Errorf("after a restart of the worker: got %+v", again.Receipt)
	}

	_, err = fixture.records.Claim(ctx, claim)
	wantError(t, err, workloads.ErrRunSuperseded)

	must(t, fixture.end(ctx, newer, exited(0)))

	ended := claimWith(t, fixture.records, newer)
	if ended.Ended == nil || ended.Ended.Outcome != string(workloads.OutcomeSucceeded) ||
		!reflect.DeepEqual(ended.Receipt, noReceipt) {
		t.Errorf("a claim of an ended instance: %+v", ended)
	}
}

// refusedCase changes a reserved instance or its claim so that the claim is refused.
type refusedCase struct {
	name   string
	before func(t *testing.T, fixture reservations, instance string, claim *workloads.Claim)
}

func refusedClaims() []refusedCase {
	update := func(statement string) func(*testing.T, reservations, string, *workloads.Claim) {
		return func(t *testing.T, fixture reservations, instance string, _ *workloads.Claim) {
			t.Helper()

			_, err := fixture.database.ExecContext(t.Context(), statement,
				fixture.key("workload_instance", instance))
			must(t, err)
		}
	}
	change := func(alter func(*workloads.Claim)) func(*testing.T, reservations, string, *workloads.Claim) {
		return func(_ *testing.T, _ reservations, _ string, claim *workloads.Claim) { alter(claim) }
	}

	return []refusedCase{
		{"another number", change(func(c *workloads.Claim) { c.Reservation++ })},
		{"an older run", change(func(c *workloads.Claim) { c.Run-- })},
		{"a run without a report", change(func(c *workloads.Claim) { c.Run++ })},
		{anotherWorker, func(t *testing.T, fixture reservations, _ string, c *workloads.Claim) {
			t.Helper()

			c.WorkerID = fixture.worker(t).id
		}},
		{"withdrawn", update("UPDATE workload_instances SET state='withdrawn' WHERE id=$1")},
		{"a stop", update(`UPDATE workload_instances SET stop_requested_at=reserved_at,
			stop_reason='user-request' WHERE id=$1`)},
		{"a request to terminate", update(`UPDATE workloads SET
			termination_requested_at=created_at WHERE id=
			(SELECT workload_id FROM workload_instances WHERE id=$1)`)},
		{"terminating", update(`UPDATE workloads SET state='terminating' WHERE id=
			(SELECT workload_id FROM workload_instances WHERE id=$1)`)},
	}
}

func checkRefusedClaims(t *testing.T, fixture reservations) {
	t.Helper()

	var noAnswer workloads.ClaimAnswer

	ctx := t.Context()

	for _, row := range refusedClaims() {
		mine := fixture.worker(t)
		instance := fixture.reserved(ctx, t, mine)
		claim := mine.claim(instance)
		row.before(t, fixture, instance, &claim)

		answer, err := fixture.records.Claim(ctx, claim)
		want := workloads.ErrClaimRefused

		switch row.name {
		case "an older run":
			want = workloads.ErrRunSuperseded
		case anotherWorker:
			want = workloads.ErrWorkloadNotFound
		}

		if !errors.Is(err, want) || !reflect.DeepEqual(answer, noAnswer) {
			t.Errorf("%s: got %+v, %v", row.name, answer, err)
		}

		if got := fixture.read(ctx, t, instance); !got.ClaimedAt.IsZero() {
			t.Errorf("%s: the instance got claimed", row.name)
		}
	}

	mine := fixture.worker(t)
	_, err := fixture.records.Claim(ctx, mine.claim(instancePrefix+"z"))
	wantError(t, err, workloads.ErrWorkloadNotFound)

	// An instance without a worker isn't this worker's either.
	instance := fixture.instance(ctx, t)
	_, err = fixture.records.Claim(ctx, mine.claim(instance))
	wantError(t, err, workloads.ErrWorkloadNotFound)
}

// Two claims at once make one claim.
func checkClaimsAtOnce(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	const rounds = 10

	for round := range rounds {
		instance := fixture.reserved(ctx, t, mine)
		claim := mine.claim(instance)
		other := make(chan workloads.ClaimAnswer, 1)

		go func() {
			answer, err := fixture.second.Claim(ctx, claim)
			if err != nil {
				t.Error(err)
			}

			other <- answer
		}()

		one := claimWith(t, fixture.records, claim)
		if two := <-other; !reflect.DeepEqual(one.Receipt, two.Receipt) ||
			one.Receipt.Control != int64(round+1) {
			t.Fatalf("got %+v and %+v", one.Receipt, two.Receipt)
		}
	}
}

// claimAfter holds the worker's row in a transaction of its own, changes the
// instance there, and claims while that transaction is open.
func (l reservations) claimAfter(
	t *testing.T, claim workloads.Claim, statements ...string,
) (workloads.ClaimAnswer, error) {
	t.Helper()

	ctx := t.Context()
	transaction, err := l.database.BeginTx(ctx, nil)
	must(t, err)

	defer func() { _ = transaction.Rollback() }()

	_, err = transaction.ExecContext(ctx, "UPDATE workers SET control_no=control_no WHERE id=$1",
		l.key("worker", claim.WorkerID))
	must(t, err)

	type result struct {
		answer workloads.ClaimAnswer
		err    error
	}

	done := make(chan result, 1)

	go func() {
		answer, err := l.second.Claim(ctx, claim)
		done <- result{answer, err}
	}()

	<-time.After(reach)

	for _, statement := range statements {
		_, err = transaction.ExecContext(
			ctx,
			statement,
			l.key("workload_instance", claim.InstanceID),
		)
		must(t, err)
	}

	must(t, transaction.Commit())

	got := <-done

	return got.answer, got.err
}

// A claim beside a withdrawal, a stop and a removal, each in both orders.
func checkClaimBeside(t *testing.T, fixture reservations) {
	t.Helper()

	checkClaimBesideWithdrawal(t, fixture)
	checkClaimBesideStop(t, fixture)
	checkClaimBesideRemoval(t, fixture)
}

const withdraw = "UPDATE workload_instances SET state='withdrawn' WHERE id=$1 AND state='reserved'"

func checkClaimBesideWithdrawal(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	// The withdrawal is first.
	instance := fixture.reserved(ctx, t, mine)
	_, err := fixture.claimAfter(t, mine.claim(instance), withdraw)
	wantError(t, err, workloads.ErrClaimRefused)

	// The claim is first, and a withdrawal finds nothing to take back.
	instance = fixture.reserved(ctx, t, mine)
	claimWith(t, fixture.records, mine.claim(instance))
	_, err = fixture.database.ExecContext(ctx, withdraw, fixture.key("workload_instance", instance))
	must(t, err)

	if got := fixture.read(ctx, t, instance); got.State != workloads.InstanceClaimed {
		t.Errorf("a withdrawal after a claim left %s", got.State)
	}
}

func checkClaimBesideStop(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	// The stop is first: it ends the instance, and the claim learns that.
	instance := fixture.reserved(ctx, t, mine)
	_, err := fixture.stop(ctx, instance, time.Second)
	must(t, err)

	ended := claimWith(t, fixture.records, mine.claim(instance))
	if ended.Ended == nil || ended.Ended.Outcome != string(workloads.OutcomeStopped) {
		t.Errorf("a claim after a stop: %+v", ended)
	}

	// The claim is first: the stop reaches its worker.
	instance = fixture.reserved(ctx, t, mine)
	claimWith(t, fixture.records, mine.claim(instance))
	notice, err := fixture.stop(ctx, instance, time.Second)
	must(t, err)

	if notice.WorkerID != mine.id {
		t.Errorf("a stop after a claim told %+v", notice)
	}

	checkStopRacesClaim(t, fixture, mine)
}

// A stop and a claim at once leave a claimed instance with its stop, or a stopped
// one without a claim.
func checkStopRacesClaim(t *testing.T, fixture reservations, mine *testWorker) {
	t.Helper()

	ctx := t.Context()

	for range 10 {
		instance := fixture.reserved(ctx, t, mine)
		stopped := make(chan error, 1)

		go func() {
			_, err := fixture.stop(ctx, instance, time.Second)
			stopped <- err
		}()

		answer := claimWith(t, fixture.second, mine.claim(instance))
		must(t, <-stopped)

		got := fixture.read(ctx, t, instance)
		claimed := answer.Ended == nil && got.State == workloads.InstanceClaimed &&
			!got.StopRequestedAt.IsZero()
		refused := answer.Ended != nil && got.State == workloads.InstanceEnded &&
			got.ClaimedAt.IsZero()

		if !claimed && !refused {
			t.Fatalf("got %+v and %+v", answer, got)
		}
	}
}

// Either the claim comes first and the forced removal loses its instance, or the
// removal comes first and nobody boots.
func checkClaimBesideRemoval(t *testing.T, fixture reservations) {
	t.Helper()

	var noAnswer workloads.ClaimAnswer

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.reserved(ctx, t, mine)
	claimWith(t, fixture.records, mine.claim(instance))
	fixture.force(ctx, t, mine)

	after := claimWith(t, fixture.records, mine.claim(instance))
	got := fixture.read(ctx, t, instance)

	if after.Ended == nil || got.Outcome != workloads.OutcomeLost || got.ClaimedAt.IsZero() {
		t.Errorf("a claim before a removal: %+v and %+v", after, got)
	}

	mine = fixture.worker(t)
	instance = fixture.reserved(ctx, t, mine)
	_, err := fixture.records.RemoveWorker(ctx, mine.id, 1, false)
	must(t, err)

	after = claimWith(t, fixture.records, mine.claim(instance))
	if after.Ended == nil || after.Ended.Reason != domain.NoWorkerFits {
		t.Errorf("a claim after a removal: %+v", after)
	}

	mine = fixture.worker(t)
	instance = fixture.reserved(ctx, t, mine)
	removed, err := fixture.claimAfter(t, mine.claim(instance),
		`UPDATE workers SET removed_at=reported_at WHERE id=
		(SELECT worker_id FROM workload_instances WHERE id=$1)`)
	wantError(t, err, workloads.ErrClaimRefused)

	if !reflect.DeepEqual(removed, noAnswer) {
		t.Errorf("a removed worker got %+v", removed)
	}
}
