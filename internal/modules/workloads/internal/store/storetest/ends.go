// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func (l *lifecycle) end(ctx context.Context, claim workloads.Claim, result workloads.Result) error {
	err := l.records.ConfirmEnd(ctx,
		workloads.EndReport{Claim: claim, Result: result, CreationMarker: true})

	return errors.Join(err)
}

func (l *lifecycle) record(
	ctx context.Context,
	claim workloads.Claim,
	result workloads.Result,
) error {
	err := l.records.RecordOutcome(ctx, workloads.OutcomeReport{Claim: claim, Result: result})

	return errors.Join(err)
}

// output sends one part of a stream as the worker that claimed the instance.
func (l *lifecycle) output(ctx context.Context, claim workloads.Claim, stream workloads.Stream,
	offset int, data []byte,
) error {
	_, err := l.service.StoreOutput(ctx, workloads.OutputPart{
		InstanceID: claim.InstanceID, WorkerID: claim.WorkerID, Run: claim.Run,
		Reservation: claim.Reservation, Stream: stream, Offset: int64(offset), Size: 0,
		Digest: domain.Digest(data),
	}, bytes.NewReader(data))

	return errors.Join(err)
}

// One message ends an instance and gives its room back, once. The first outcome
// stays, and what didn't arrive is missing.
func checkEnds(t *testing.T, fixture *lifecycle) {
	t.Helper()

	checkRepeatedEnd(t, fixture)
	checkReportedPatchFailure(t, fixture)
	checkEndAroundOutcome(t, fixture)
	checkAbsentOutput(t, fixture)
	checkEndsAtOnce(t, fixture)
	checkAnyOrder(t, fixture)
}

// A repeated end, as after a lost answer, changes nothing, also not a newer
// instance of the same workload.
func checkRepeatedEnd(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	instance, waiting := fixture.claimed(ctx, t, mine), fixture.instance(ctx, t)

	for name, claim := range notHeld(mine, other, instance, waiting) {
		err := fixture.end(ctx, claim, exited(0))
		if !errors.Is(err, notHeldWith(name)) {
			t.Errorf("%s: got %v", name, err)
		}
	}

	must(t, fixture.end(ctx, mine.claim(instance), exited(0)))

	want := fixture.read(ctx, t, instance)
	if want.State != workloads.InstanceEnded || want.Outcome != workloads.OutcomeSucceeded ||
		want.EndedAt.IsZero() || fixture.room(ctx, t, mine) != 0 {
		t.Errorf("got %s %s, ended %s", want.State, want.Outcome, want.EndedAt)
	}

	newer := fixture.again(ctx, t, mine, instance)
	must(t, fixture.end(ctx, mine.claim(instance), exited(1)))
	must(t, fixture.record(ctx, mine.claim(instance), exited(1)))

	got := fixture.read(ctx, t, instance)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	if state := fixture.read(ctx, t, newer).State; state != workloads.InstanceClaimed ||
		fixture.room(ctx, t, mine) != 1 {
		t.Errorf("the newer instance is %s", state)
	}
}

// The end keeps why the worker stored no patch, also over a repeated end. A stored
// patch stands over a reported failure.
func checkReportedPatchFailure(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	end := func(instance string, failure workloads.PatchFailure) workloads.InstancePatch {
		must(t, errors.Join(fixture.records.ConfirmEnd(ctx, workloads.EndReport{
			Claim: mine.claim(instance), Result: exited(0), CreationMarker: true,
			PatchFailure: failure,
		})))

		return fixture.read(ctx, t, instance).Patch
	}

	for _, failure := range []workloads.PatchFailure{workloads.PatchTooLarge, workloads.PatchMissing} {
		bare, stored := fixture.claimed(ctx, t, mine), fixture.claimed(ctx, t, mine)
		must(t, errors.Join(fixture.service.StorePatch(ctx, workloads.PatchUpload{
			Claim: mine.claim(stored), Digest: domain.Digest(nil),
		}, bytes.NewReader(nil))))

		first, again := end(bare, failure), end(bare, "")
		if first.Failure != failure || again.Failure != failure || first.Stored != nil {
			t.Errorf("reported %s: got %+v, then %+v", failure, first, again)
		}

		if got := end(stored, failure); got.Failure != "" || got.Stored == nil {
			t.Errorf("a stored patch and %s: got %+v", failure, got)
		}
	}
}

// again adds the next instance of an instance's workload, and claims it.
func (l *lifecycle) again(
	ctx context.Context, t *testing.T, member *testWorker, instance string,
) string {
	t.Helper()

	next := l.next(ctx, t, l.parents[instance])
	must(
		t,
		ClaimInstance(ctx, l.database, l.key("workload_instance", next), member.key, claimNumber),
	)

	return next
}

// An end can come before its outcome, and an outcome before its end. The first
// one stays, with its expected sizes and the first time of the main process.
func checkEndAroundOutcome(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	early, late := fixture.claimed(ctx, t, mine), fixture.claimed(ctx, t, mine)

	must(t, fixture.end(ctx, mine.claim(early), exited(0)))
	must(t, fixture.record(ctx, mine.claim(early), exited(1)))

	if got := fixture.read(ctx, t, early); got.Outcome != workloads.OutcomeSucceeded {
		t.Errorf("an outcome after the end: got %s", got.Outcome)
	}

	// The outcome knows no time, and the end brings it.
	untimed := exited(1)
	untimed.StartedAt, untimed.FinishedAt = time.Time{}, time.Time{}
	untimed.Stdout.Size = 5
	must(t, fixture.record(ctx, mine.claim(late), untimed))
	must(t, fixture.end(ctx, mine.claim(late), exited(0)))

	got := fixture.read(ctx, t, late)
	if got.Outcome != workloads.OutcomeFailed || !got.StartedAt.Equal(atHour(second)) ||
		got.Stdout.State() != workloads.StreamMissing || !got.OutputMissing {
		t.Errorf("got %s at %s, stdout %s", got.Outcome, got.StartedAt, got.Stdout.State())
	}
}

// Bytes that the worker counts and the server doesn't have are missing, whatever
// the worker says.
func checkAbsentOutput(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	instance := fixture.claimed(ctx, t, mine)
	claim := mine.claim(instance)

	const written = "all of it"

	must(t, fixture.output(ctx, claim, workloads.Stdout, 0, []byte(written)))

	result := exited(0)
	result.Stdout.Size, result.Stderr.Size = int64(len(written)), 1
	must(t, fixture.end(ctx, claim, result))

	got := fixture.read(ctx, t, instance)
	if got.Stdout.State() != workloads.StreamComplete ||
		got.Stderr.State() != workloads.StreamMissing || !got.Stderr.Missing ||
		!got.OutputMissing {
		t.Errorf("got %s and %s", got.Stdout.State(), got.Stderr.State())
	}

	// An ended instance takes no new part.
	err := fixture.output(ctx, claim, workloads.Stderr, 0, []byte("x"))
	wantError(t, err, workloads.ErrOutputRefused)
}

// Two ends at the same moment leave one outcome, and give the room back once.
func checkEndsAtOnce(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)

	const rounds = 10

	for range rounds {
		instance := fixture.claimed(ctx, t, mine)
		before := fixture.read(ctx, t, instance).Revision

		var (
			both sync.WaitGroup
			errs [2]error
		)

		for index := range errs {
			both.Go(func() { errs[index] = fixture.end(ctx, mine.claim(instance), exited(index)) })
		}

		both.Wait()
		must(t, errors.Join(errs[0], errs[1]))

		got := fixture.read(ctx, t, instance)
		succeeded := got.Outcome == workloads.OutcomeSucceeded

		if got.State != workloads.InstanceEnded || got.ExitCode == nil ||
			succeeded != (*got.ExitCode == 0) || got.Revision != before+1 {
			t.Fatalf("got %s %s, revision %d after %d",
				got.State, got.Outcome, got.Revision, before)
		}
	}
}

// perStream has a zero value for each of the two streams.
func perStream[T any]() map[workloads.Stream]T {
	var zero T

	return map[workloads.Stream]T{workloads.Stdout: zero, workloads.Stderr: zero}
}

// endModel is what the messages that the server took say about one instance.
type endModel struct {
	outcome  workloads.Outcome
	ended    bool
	sent     map[workloads.Stream]int
	expected map[workloads.Stream]int64
	absent   map[workloads.Stream]bool
}

// Over any order, repetition and loss of outcomes, ends and output parts, the
// outcome never changes, the room gets free exactly once, and missing output
// never goes unnoticed.
func checkAnyOrder(t *testing.T, fixture *lifecycle) {
	t.Helper()

	mine := fixture.worker(t)

	rapid.Check(t, func(run *rapid.T) {
		instance := fixture.claimed(run.Context(), t, mine)
		claim := mine.claim(instance)
		model := &endModel{
			outcome: "", ended: false, sent: perStream[int](),
			expected: perStream[int64](), absent: perStream[bool](),
		}

		run.Repeat(map[string]func(*rapid.T){
			"part":    func(run *rapid.T) { model.part(run, fixture, claim) },
			"outcome": func(run *rapid.T) { model.message(run, fixture, claim, false, mayLose(run)) },
			"end":     func(run *rapid.T) { model.message(run, fixture, claim, true, mayLose(run)) },
			"":        func(run *rapid.T) { model.check(t, run, fixture, instance) },
		})

		// A worker repeats the end until it gets through.
		model.message(run, fixture, claim, true, false)
		model.check(t, run, fixture, instance)

		if taken := fixture.room(run.Context(), t, mine); taken != 0 {
			run.Fatalf("the worker has %d taken rooms after the end", taken)
		}
	})
}

// part sends the next part of a stream. A lost one never gets to the server.
func (m *endModel) part(run *rapid.T, fixture *lifecycle, claim workloads.Claim) {
	stream := rapid.SampledFrom([]workloads.Stream{workloads.Stdout, workloads.Stderr}).
		Draw(run, "stream")
	if rapid.Bool().Draw(run, "lost") {
		return
	}

	const part = "1234"

	err := fixture.output(run.Context(), claim, stream, m.sent[stream], []byte(part))
	if m.ended || m.absent[stream] {
		// An ended instance refuses a new part, and a missing stream stops it.
		if err != nil && !errors.Is(err, workloads.ErrOutputRefused) {
			run.Fatalf("a part that's too late: %v", err)
		}

		return
	}

	expect(run, "part", err, nil)

	m.sent[stream] += len(part)
}

// mayLose draws whether a message is lost on the way to the server.
func mayLose(run *rapid.T) bool { return rapid.Bool().Draw(run, "lost on the way there") }

// message sends an outcome or an end with any result. A lost one changes
// nothing. An answer that's lost is the same as a repetition.
func (m *endModel) message(
	run *rapid.T, fixture *lifecycle, claim workloads.Claim, end, lost bool,
) {
	result := exited(rapid.IntRange(0, 1).Draw(run, "code"))
	sizes := rapid.SampledFrom([]int64{0, 4, 8})
	result.Stdout = workloads.ResultStream{
		Size: sizes.Draw(run, "stdout"), Missing: rapid.Bool().Draw(run, "stdout missing"),
	}
	result.Stderr = workloads.ResultStream{Size: sizes.Draw(run, "stderr"), Missing: false}

	if lost {
		return
	}

	send := fixture.record
	if end {
		send = fixture.end
	}

	expect(run, "message", send(run.Context(), claim, result), nil)

	if m.ended || !end && m.outcome != "" {
		return
	}

	if m.outcome == "" {
		outcome, _ := result.Verdict()
		m.outcome = workloads.Outcome(outcome)
	}

	m.tell(workloads.Stdout, result.Stdout)
	m.tell(workloads.Stderr, result.Stderr)

	m.ended = end
}

// tell records what a message says about one stream.
func (m *endModel) tell(stream workloads.Stream, told workloads.ResultStream) {
	m.expected[stream] = max(m.expected[stream], told.Size)
	m.absent[stream] = m.absent[stream] || told.Missing
}

func (m *endModel) check(t *testing.T, run *rapid.T, fixture *lifecycle, instance string) {
	t.Helper()

	got := fixture.read(run.Context(), t, instance)
	expectSame(run, "outcome", got.Outcome == m.outcome, got.Outcome, m.outcome)
	expectSame(run, "state", m.ended == (got.State == workloads.InstanceEnded), got.State, m.ended)

	if !m.ended {
		return
	}

	m.checkStream(run, workloads.Stdout, got.Stdout, got.OutputMissing)
	m.checkStream(run, workloads.Stderr, got.Stderr, got.OutputMissing)
}

func (m *endModel) checkStream(
	run *rapid.T, stream workloads.Stream, output workloads.Output, noticed bool,
) {
	missing := m.absent[stream] || int64(m.sent[stream]) != m.expected[stream]
	state := output.State()
	expectSame(run, "stream", output.Sealed && missing == (state == workloads.StreamMissing),
		state, missing)

	if missing && !noticed {
		run.Fatalf("the instance doesn't say that output is missing")
	}
}
