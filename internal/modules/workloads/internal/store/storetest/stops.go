// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// stop asks an instance to stop.
func (l *lifecycle) stop(ctx context.Context, instance string, grace time.Duration) (
	workloads.Notice, error,
) {
	notice, err := l.records.StopInstance(ctx, defaultProject, l.parents[instance], instance, grace)

	return notice, errors.Join(err)
}

// tells says whether a notice has something new for a worker.
func tells(notice workloads.Notice) bool { return notice.Number != 0 || notice.WorkerID != "" }

// A stop marks an instance for good. It ends one without a claim at once, and never
// changes an outcome.
func checkStops(t *testing.T, fixture *lifecycle) {
	t.Helper()

	checkUnclaimedStops(t, fixture)
	checkClaimedStops(t, fixture)
	checkStopBesideEnd(t, fixture)
	checkStopBesideStop(t, fixture)
	checkStopSignal(t, fixture)
	checkAttended(t, fixture)
}

func checkUnclaimedStops(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	for _, state := range []workloads.InstanceState{
		workloads.InstanceHeld, workloads.InstanceWaiting, workloads.InstanceReserved, workloads.InstanceWithdrawn,
	} {
		instance := fixture.instance(ctx, t)
		fixture.move(ctx, t, instance, state, mine)

		notice, err := fixture.stop(ctx, instance, time.Second)
		must(t, err)

		if tells(notice) {
			t.Errorf("a stop of a %s instance told a worker: %+v", state, notice)
		}

		checkStopped(t, state, fixture.read(ctx, t, instance))
	}

	if taken := fixture.room(ctx, t, mine); taken != 0 {
		t.Errorf("stopped instances take %d rooms", taken)
	}

	_, err := fixture.records.StopInstance(ctx, defaultProject, workloadPrefix+"z",
		fixture.instance(ctx, t), time.Second)
	wantError(t, err, workloads.ErrWorkloadNotFound)
}

// checkStopped expects an instance that a stop has ended before any claim.
func checkStopped(t *testing.T, state workloads.InstanceState, got workloads.Instance) {
	t.Helper()

	if got.State != workloads.InstanceEnded || got.Outcome != workloads.OutcomeStopped ||
		got.StopReason != "user-request" || got.StopRequestedAt.IsZero() || got.EndedAt.IsZero() {
		t.Errorf("a stop of a %s instance: %+v", state, got)
	}

	if got.OutputMissing || got.Stdout.State() != workloads.StreamEmpty ||
		got.Stderr.State() != workloads.StreamEmpty {
		t.Errorf("a stopped %s instance has the streams %+v and %+v", state, got.Stdout, got.Stderr)
	}
}

// move puts an instance of a worker into a state before a claim.
func (l *lifecycle) move(ctx context.Context, t *testing.T, instance string,
	state workloads.InstanceState, member *testWorker,
) {
	t.Helper()

	set := "state=$2"
	args := []any{l.key("workload_instance", instance), string(state)}

	if state == workloads.InstanceReserved || state == workloads.InstanceWithdrawn {
		set += ", worker_id=$3, reservation_no=2, reserved_at=created_at"

		args = append(args, member.key)
	}

	_, err := l.database.ExecContext(
		ctx,
		"UPDATE workload_instances SET "+set+" WHERE id=$1",
		args...,
	)
	must(t, err)
}

// A claimed instance keeps its room, and each stop gets the next number of its
// worker. A second stop only shortens the grace, and a stop of an ended instance
// changes nothing.
func checkClaimedStops(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	first, second := fixture.claimed(ctx, t, mine), fixture.claimed(ctx, t, mine)
	must(t, fixture.record(ctx, mine.claim(second), exited(0)))
	before := fixture.read(ctx, t, second)

	one, err := fixture.stop(ctx, first, time.Minute)
	must(t, err)
	two, err := fixture.stop(ctx, second, time.Second)
	must(t, err)

	if one.WorkerID != mine.id || two.Number != one.Number+1 {
		t.Errorf("got the notices %+v and %+v", one, two)
	}

	got := fixture.read(ctx, t, first)
	if got.State != workloads.InstanceClaimed || got.Outcome != "" || got.StopRequestedAt.IsZero() {
		t.Errorf("a stopped claimed instance: %+v", got)
	}

	if after := fixture.read(ctx, t, second); after.Outcome != before.Outcome {
		t.Errorf("a stop changed the outcome to %s", after.Outcome)
	}

	checkSecondStop(t, fixture, mine, first)
}

// A second stop with the same or a longer grace changes nothing. A shorter one
// shortens the first and tells the worker again, and a stop of an ended instance
// changes nothing.
func checkSecondStop(t *testing.T, fixture *lifecycle, mine *testWorker, instance string) {
	t.Helper()

	ctx := t.Context()
	got := fixture.read(ctx, t, instance)

	again, err := fixture.stop(ctx, instance, time.Minute)
	must(t, err)

	if tells(again) || !reflect.DeepEqual(fixture.read(ctx, t, instance), got) ||
		fixture.grace(ctx, t, instance) != time.Minute {
		t.Errorf("a second stop: %+v, grace %s", again, fixture.grace(ctx, t, instance))
	}

	shorter, err := fixture.stop(ctx, instance, 0)
	must(t, err)

	if after := fixture.read(
		ctx,
		t,
		instance,
	); !tells(shorter) ||
		fixture.grace(ctx, t, instance) != 0 ||
		!after.StopRequestedAt.Equal(got.StopRequestedAt) {
		t.Errorf("a shorter stop: %+v, grace %s", shorter, fixture.grace(ctx, t, instance))
	}

	const both = 2

	if taken := fixture.room(ctx, t, mine); taken != both {
		t.Errorf("got %d taken rooms, want %d", taken, both)
	}

	must(t, fixture.end(ctx, mine.claim(instance), exited(1)))
	ended := fixture.read(ctx, t, instance)
	_, err = fixture.stop(ctx, instance, time.Second)
	must(t, err)

	if after := fixture.read(ctx, t, instance); !reflect.DeepEqual(after, ended) ||
		after.StopRequestedAt.IsZero() {
		t.Errorf("a stop of an ended instance: %+v, want %+v", after, ended)
	}
}

func (l *lifecycle) grace(ctx context.Context, t *testing.T, instance string) time.Duration {
	t.Helper()

	var grace int64

	must(t, l.database.QueryRowContext(ctx,
		"SELECT termination_grace FROM workload_instances WHERE id=$1",
		l.key("workload_instance", instance)).Scan(&grace))

	return time.Duration(grace)
}

// A stop beside an end leaves the outcome of the end, whichever comes first.
func checkStopBesideEnd(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	const rounds = 10

	for range rounds {
		instance := fixture.claimed(ctx, t, mine)

		var (
			both     sync.WaitGroup
			ended    error
			stopping error
		)

		both.Go(func() { ended = fixture.end(ctx, mine.claim(instance), exited(0)) })
		both.Go(func() { _, stopping = fixture.stop(ctx, instance, time.Second) })
		both.Wait()
		must(t, errors.Join(ended, stopping))

		got := fixture.read(ctx, t, instance)
		if got.State != workloads.InstanceEnded || got.Outcome != workloads.OutcomeSucceeded {
			t.Fatalf("got %s, %s", got.State, got.Outcome)
		}
	}
}

// Two stops at once give one number to the worker.
func checkStopBesideStop(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	const rounds = 10

	for range rounds {
		instance := fixture.claimed(ctx, t, mine)

		var (
			both    sync.WaitGroup
			notices [2]workloads.Notice
			errs    [2]error
		)

		for index := range notices {
			both.Go(func() {
				notices[index], errs[index] = fixture.stop(ctx, instance, time.Second)
			})
		}

		both.Wait()
		must(t, errors.Join(errs[0], errs[1]))

		if tells(notices[0]) == tells(notices[1]) {
			t.Fatalf("got the notices %+v", notices)
		}
	}
}
