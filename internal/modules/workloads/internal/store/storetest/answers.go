// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"reflect"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// answer saves the worker's next report with these instances, and returns what the
// server answers to it.
func (l *lifecycle) answer(ctx context.Context, t *testing.T, member *testWorker,
	instances ...workloads.InstanceReport,
) workloads.Answer {
	t.Helper()

	l.send(ctx, t, member, instances...)

	answer, err := l.records.ReportAnswer(ctx, member.report)
	must(t, err)

	return answer
}

// entry is the report of an instance with the reservation that claimNumber gave.
func entry(instance string) workloads.InstanceReport {
	return running(instance, workloads.PhaseRunning, time.Time{})
}

// unknownStop is the stop of an entry that the server doesn't know.
func unknownStop(instance string, reservation int64) workloads.Stop {
	return workloads.Stop{
		InstanceID: instance, Reservation: reservation, Number: 0, Reason: "unknown",
		Signal: workloads.Terminate, Grace: workloads.DefaultTerminationGrace, Unknown: true,
	}
}

// Each answer lists the stops of its own worker until their ends are confirmed,
// and one for each entry that the server doesn't know.
func checkAnswers(t *testing.T, fixture *lifecycle) {
	t.Helper()

	checkPendingStops(t, fixture)
	checkUnknownEntries(t, fixture)
}

func checkPendingStops(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)

	if got := fixture.answer(ctx, t, mine); got.Control != 0 || got.Stops != nil {
		t.Errorf("a worker without instances got %+v", got)
	}

	first, second := fixture.claimed(ctx, t, mine), fixture.claimed(ctx, t, mine)
	theirs := fixture.claimed(ctx, t, other)

	_, err := fixture.stop(ctx, first, time.Second)
	must(t, err)
	_, err = fixture.stop(ctx, theirs, time.Second)
	must(t, err)
	_, err = fixture.stop(ctx, second, time.Minute)
	must(t, err)

	want := workloads.Answer{
		Replaced: false,
		Control:  fixture.control(ctx, t, mine),
		Stops:    nil,
		Reserved: nil,
	}
	for _, stopped := range []struct {
		instance string
		grace    time.Duration
	}{{first, time.Second}, {second, time.Minute}} {
		want.Stops = append(want.Stops, workloads.Stop{
			InstanceID: stopped.instance, Reservation: claimNumber,
			Number: want.Control - 1 + int64(len(want.Stops)), Reason: "user-request",
			Signal: workloads.Terminate, Grace: stopped.grace, Unknown: false,
		})
	}

	// The stops stay, whether the worker lists the instances or not, also after an
	// outcome.
	must(t, fixture.record(ctx, mine.claim(first), exited(0)))

	for _, entries := range [][]workloads.InstanceReport{nil, {entry(first), entry(second)}, nil} {
		got := fixture.answer(ctx, t, mine, entries...)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}

	must(t, fixture.end(ctx, mine.claim(first), exited(0)))

	got := fixture.answer(ctx, t, mine)
	if len(got.Stops) != 1 || got.Stops[0].InstanceID != second {
		t.Errorf("after the end: %+v", got)
	}

	checkReplaced(t, fixture, mine)
}

// An older report gets no list.
func checkReplaced(t *testing.T, fixture *lifecycle, mine *testWorker) {
	t.Helper()

	ctx := t.Context()
	older := mine.next()
	fixture.send(ctx, t, mine)

	got, err := fixture.records.ReportAnswer(ctx, older)
	must(t, err)

	if !reflect.DeepEqual(
		got,
		workloads.Answer{Replaced: true, Control: 0, Stops: nil, Reserved: nil},
	) {
		t.Errorf("a replaced report got %+v", got)
	}
}

func (l *lifecycle) control(ctx context.Context, t *testing.T, member *testWorker) int64 {
	t.Helper()

	var number int64

	must(t, l.database.QueryRowContext(ctx, "SELECT control_no FROM workers WHERE id=$1",
		member.key).Scan(&number))

	return number
}

func checkUnknownEntries(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	held, ended := fixture.claimed(ctx, t, mine), fixture.claimed(ctx, t, mine)
	theirs, waiting := fixture.claimed(ctx, t, other), fixture.instance(ctx, t)
	reserved, withdrawn := fixture.instance(ctx, t), fixture.instance(ctx, t)
	fixture.move(ctx, t, reserved, workloads.InstanceReserved, mine)
	fixture.move(ctx, t, withdrawn, workloads.InstanceWithdrawn, mine)
	must(t, fixture.end(ctx, mine.claim(ended), exited(0)))

	absent := typeid.New("workload_instance", time.Now(), idbytes.New())
	moved := entry(held)
	moved.Reservation++

	got := fixture.answer(ctx, t, mine, entry(held), entry(reserved), entry(ended),
		entry(theirs), entry(waiting), entry(withdrawn), entry(absent), moved, entry(absent))
	want := []workloads.Stop{
		unknownStop(ended, claimNumber), unknownStop(theirs, claimNumber),
		unknownStop(waiting, claimNumber), unknownStop(withdrawn, claimNumber),
		unknownStop(absent, claimNumber), unknownStop(held, claimNumber+1),
	}

	if !reflect.DeepEqual(got.Stops, want) {
		t.Errorf("got %+v, want %+v", got.Stops, want)
	}

	// The other worker's instance goes on.
	if got := fixture.answer(ctx, t, other, entry(theirs)); got.Stops != nil {
		t.Errorf("the other worker got %+v", got.Stops)
	}
}
