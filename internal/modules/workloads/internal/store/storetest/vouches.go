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
)

// The run of a worker that started once more, and the number of a workload's
// second instance.
const laterRun, nextNumber = 2, 2

// Vouching checks who may get a token for an instance, and whether a token still
// counts.
func Vouching(t *testing.T, first, second *Server, database *sql.DB, postgres bool) {
	t.Helper()

	fixture := reservations{
		lifecycle: &lifecycle{newContentFixture(t, first, database, postgres)}, second: second,
	}

	checkStrangers(t, fixture)
	checkRestartedWorker(t, fixture)
	checkSameAnswerForUnknown(t, fixture)
	checkOldNumbers(t, fixture)
	checkWorkspaceRecord(t, fixture)
	checkRemovedHolder(t, fixture)
	checkVouchBesideEnd(t, fixture)
}

// holding returns a new worker and an instance that it has claimed.
func (l reservations) holding(t *testing.T) (*testWorker, string) {
	t.Helper()

	member := l.worker(t)
	instance := l.reserved(t.Context(), t, member)
	claimWith(t, l.records, member.claim(instance))

	return member, instance
}

// vouch asks for a token of the instance in the worker's latest run.
func (l reservations) vouch(
	ctx context.Context, member *testWorker, instance string,
) (workloads.Vouched, error) {
	return l.records.Vouch(ctx, member.id, member.report.Run, instance)
}

func (l reservations) wantVouched(t *testing.T, member *testWorker, instance string, number int64) {
	t.Helper()

	got, err := l.vouch(t.Context(), member, instance)
	must(t, err)

	want := workloads.Vouched{WorkloadID: l.parents[instance], Number: number}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// wantNothing expects a refusal that comes with nothing to sign.
func (l reservations) wantNothing(
	t *testing.T, workerID string, run int64, instance string, want error,
) {
	t.Helper()

	var nothing workloads.Vouched

	got, err := l.records.Vouch(t.Context(), workerID, run, instance)
	if !errors.Is(err, want) || got != nothing {
		t.Errorf("got %+v and %v, want %v", got, err, want)
	}
}

// confirmEnd ends the claimed instance, as its worker's confirmation does.
func (l reservations) confirmEnd(
	ctx context.Context,
	t *testing.T,
	member *testWorker,
	instance string,
) {
	t.Helper()

	var result workloads.Result

	code := 0
	result.ExitCode, result.StartedAt, result.FinishedAt = &code, time.Now(), time.Now()

	must(t, l.records.ConfirmEnd(ctx, workloads.EndReport{
		Claim: member.claim(instance), Result: result, CreationMarker: true,
	}))
}

// Another worker, one that nobody knows, an older run, a reservation without a claim
// and an instance that has ended get nothing. A requested stop still gets a token.
func checkStrangers(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine, instance := fixture.holding(t)
	other := fixture.worker(t)

	fixture.wantVouched(t, mine, instance, 1)
	fixture.wantNothing(t, other.id, 1, instance, workloads.ErrClaimRefused)
	fixture.wantNothing(t, workerPrefix+"z", 1, instance, workloads.ErrClaimRefused)
	fixture.wantNothing(t, mine.id, 0, instance, workloads.ErrRunSuperseded)

	_, err := fixture.stop(ctx, instance, time.Second)
	must(t, err)
	fixture.wantVouched(t, mine, instance, 1)

	// A token of a stopped instance still counts, and the record says that it stops.
	stopped, err := fixture.records.Current(ctx, fixture.parents[instance], 1)
	if err != nil || !stopped.Stopped {
		t.Errorf("a stopped instance: got %+v and %v", stopped, err)
	}

	fixture.confirmEnd(ctx, t, mine, instance)
	fixture.wantNothing(t, mine.id, 1, instance, workloads.ErrInstanceEnded)

	waiting := fixture.instance(ctx, t)
	fixture.wantNothing(t, mine.id, 1, waiting, workloads.ErrClaimRefused)

	reserved := fixture.reserved(ctx, t, mine)
	fixture.wantNothing(t, mine.id, 1, reserved, workloads.ErrClaimRefused)

	// A reservation that ends without a claim has no machine for its worker to end.
	_, err = fixture.stop(ctx, reserved, time.Second)
	must(t, err)
	fixture.wantNothing(t, mine.id, 1, reserved, workloads.ErrClaimRefused)
}

// A worker that started again keeps its instances, and its older run gets nothing.
func checkRestartedWorker(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine, instance := fixture.holding(t)

	mine.report.Run, mine.report.Sequence = laterRun, 0
	fixture.send(ctx, t, mine, running(instance, workloads.PhaseRunning, time.Now()))

	fixture.wantVouched(t, mine, instance, 1)
	fixture.wantNothing(t, mine.id, 1, instance, workloads.ErrRunSuperseded)

	// The next run asks before its first report.
	mine.report.Run = laterRun + 1
	fixture.wantVouched(t, mine, instance, 1)
}

// An instance of another worker, in each state, looks like one that doesn't exist,
// in the text of the error too, and also to an older run.
func checkSameAnswerForUnknown(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	theirs, ended := fixture.holding(t)
	fixture.confirmEnd(ctx, t, theirs, ended)
	holder, claimed := fixture.holding(t)
	reserved := fixture.reserved(ctx, t, fixture.worker(t))
	mine := fixture.worker(t)

	mine.report.Run, mine.report.Sequence = laterRun, 0
	fixture.send(ctx, t, mine)

	strange := []string{claimed, ended, reserved, fixture.instance(ctx, t), "broken"}

	for run, want := range map[int64]error{
		1: workloads.ErrRunSuperseded, laterRun: workloads.ErrClaimRefused,
	} {
		_, unknown := fixture.records.Vouch(ctx, mine.id, run, instancePrefix+"z")
		wantError(t, unknown, want)

		for _, instance := range strange {
			_, err := fixture.records.Vouch(ctx, mine.id, run, instance)
			if err == nil || !errors.Is(err, want) || err.Error() != unknown.Error() {
				t.Errorf("run %d, %s: got %v, want %v", run, instance, err, unknown)
			}
		}
	}

	fixture.wantVouched(t, holder, claimed, 1)
}

func (l reservations) wantCurrent(t *testing.T, workload string, number int64, instance string) {
	t.Helper()

	got, err := l.records.Current(t.Context(), workload, number)

	want := workloads.CurrentInstance{
		ID: instance, ProjectID: defaultProject, LLMProfile: "", Stopped: false,
		Credentials: nil,
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("number %d: got %+v and %v, want %+v", number, got, err, want)
	}
}

func (l reservations) wantNotCurrent(t *testing.T, workload string, numbers ...int64) {
	t.Helper()

	var nothing workloads.CurrentInstance

	for _, number := range numbers {
		got, err := l.records.Current(t.Context(), workload, number)
		if !errors.Is(err, workloads.ErrInstanceNotCurrent) || !reflect.DeepEqual(got, nothing) {
			t.Errorf("number %d of %s: got %+v and %v", number, workload, got, err)
		}
	}
}

// An old number fails at each moment from the end of its instance through the claim
// of the next one, and after it.
func checkOldNumbers(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine, first := fixture.holding(t)
	workload := fixture.parents[first]

	fixture.wantCurrent(t, workload, 1, first)
	fixture.wantNotCurrent(t, workload, -1, 0, nextNumber)
	fixture.wantNotCurrent(t, "broken", 1)
	fixture.wantNotCurrent(t, workloadPrefix+"z", 1)

	fixture.confirmEnd(ctx, t, mine, first)
	fixture.wantNotCurrent(t, workload, 1, nextNumber)

	next := fixture.next(ctx, t, workload)
	fixture.wantNotCurrent(t, workload, 1, nextNumber)

	fixture.reserve(ctx, t, next, mine, claimNumber)
	fixture.wantNotCurrent(t, workload, 1, nextNumber)

	claimWith(t, fixture.records, mine.claim(next))
	fixture.wantCurrent(t, workload, nextNumber, next)
	fixture.wantNotCurrent(t, workload, 1)
	fixture.wantVouched(t, mine, next, nextNumber)
	fixture.wantNothing(t, mine.id, 1, first, workloads.ErrInstanceEnded)

	// No rule of the server brings an ended instance back. If one is back all the
	// same, its number stays old.
	fixture.confirmEnd(ctx, t, mine, next)

	_, err := fixture.database.ExecContext(ctx, `UPDATE workload_instances
		SET state='claimed', ended_at=NULL, outcome=NULL, exit_code=NULL WHERE id=$1`,
		fixture.key("workload_instance", first))
	must(t, err)
	fixture.wantNotCurrent(t, workload, 1, nextNumber)
}

// The first record of a workspace stays. An instance with a stop, one that has ended
// and another number record nothing.
func checkWorkspaceRecord(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine, instance := fixture.holding(t)
	workload := fixture.parents[instance]
	first := workloads.WorkspaceStatus{
		Commit: "1111111111111111111111111111111111111111", Branch: "main",
	}
	later := workloads.WorkspaceStatus{
		Commit: "2222222222222222222222222222222222222222", Branch: "",
	}
	record := func(number int64, status workloads.WorkspaceStatus) error {
		return fixture.records.RecordWorkspace(ctx, workload, number, status)
	}

	wantError(t, record(nextNumber, later), workloads.ErrInstanceNotCurrent)
	must(t, record(1, first))
	must(t, record(1, later))

	_, err := fixture.stop(ctx, instance, time.Second)
	must(t, err)
	wantError(t, record(1, later), workloads.ErrClaimRefused)

	fixture.confirmEnd(ctx, t, mine, instance)
	wantError(t, record(1, later), workloads.ErrInstanceNotCurrent)

	got, err := fixture.records.Record(ctx, defaultProject, workload)
	must(t, err)

	if got.Workspace != first {
		t.Errorf("the workload's workspace = %+v", got.Workspace)
	}
}

// A removal ends the instances of a worker. A token fails for a removed worker even
// if an instance of it were still open.
func checkRemovedHolder(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	forced, lost := fixture.holding(t)
	record, err := fixture.records.ReadWorker(ctx, forced.id)
	must(t, err)
	_, err = fixture.records.RemoveWorker(ctx, forced.id, record.Revision, true)
	must(t, err)

	fixture.wantNothing(t, forced.id, 1, lost, workloads.ErrClaimRefused)
	fixture.wantNotCurrent(t, fixture.parents[lost], 1)

	gone, open := fixture.holding(t)
	_, err = fixture.database.ExecContext(ctx,
		"UPDATE workers SET removed_at=created_at WHERE id=$1", gone.key)
	must(t, err)

	fixture.wantNothing(t, gone.id, 1, open, workloads.ErrClaimRefused)
	fixture.wantNotCurrent(t, fixture.parents[open], 1)
}

// A vouch that comes while an end is being written waits for it, and gets nothing.
func checkVouchBesideEnd(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	mine, instance := fixture.holding(t)
	done := make(chan error, 1)

	must(t, fixture.records.InTx(ctx, func(inside context.Context) error {
		fixture.confirmEnd(inside, t, mine, instance)

		go func() {
			_, err := fixture.second.Vouch(ctx, mine.id, 1, instance)
			done <- err
		}()

		select {
		case err := <-done:
			t.Errorf("the vouch didn't wait for the end: %v", err)

			done <- err
		case <-time.After(reach):
		}

		return nil
	}))

	wantError(t, <-done, workloads.ErrInstanceEnded)
}
