// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// complete is the worker's next report with all of its starts, and the control
// number that it has stored.
func (member *testWorker) complete(
	control int64,
	starts ...workloads.StartReport,
) workloads.Report {
	report := member.next(starts...)
	report.Complete, report.Control = true, &control

	return report
}

func (l *lifecycle) deliver(ctx context.Context, t *testing.T, report workloads.Report) {
	t.Helper()

	must(t, l.records.SaveWorkerReport(ctx, report))
}

// A start ends as lost only if a complete report of the current run, the newest
// one, covers its claim and leaves it out.
func checkLost(t *testing.T, fixture *lifecycle) {
	t.Helper()

	checkEachCondition(t, fixture)
	checkLostAfterOutcome(t, fixture)
	checkReportOvertakesEnd(t, fixture)
	checkStandIn(t, fixture)
}

// Each condition alone isn't enough.
func checkEachCondition(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine, other := fixture.worker(t), fixture.worker(t)
	start := fixture.claimed(ctx, t, mine)
	claim := mine.claim(start)

	must(t, fixture.output(ctx, claim, workloads.Stdout, 0, []byte("half")))

	control := fixture.control(ctx, t, mine)
	moved := entry(start)
	moved.Reservation++

	incomplete := mine.complete(control)
	incomplete.Complete = false
	numberless := mine.complete(control)
	numberless.Control = nil
	stale := mine.complete(control)

	fixture.deliver(ctx, t, incomplete)
	fixture.deliver(ctx, t, numberless)
	fixture.deliver(ctx, t, mine.complete(control-1))
	fixture.deliver(ctx, t, mine.complete(control, entry(start)))
	fixture.deliver(ctx, t, mine.complete(control, moved))
	fixture.deliver(ctx, t, stale)
	fixture.deliver(ctx, t, older(mine.complete(control)))
	fixture.deliver(ctx, t, other.complete(control+1))

	if got := fixture.read(
		ctx,
		t,
		start,
	); got.State != workloads.StartClaimed ||
		got.Outcome != "" {
		t.Fatalf("got %s, %s", got.State, got.Outcome)
	}

	fixture.deliver(ctx, t, mine.complete(control))

	checkLostStart(t, fixture, mine, start)
}

// checkLostStart expects a start that the server has ended as lost, about whose
// command nobody knows anything.
func checkLostStart(t *testing.T, fixture *lifecycle, mine *testWorker, start string) {
	t.Helper()

	ctx := t.Context()
	got := fixture.read(ctx, t, start)

	if got.State != workloads.StartEnded || got.Outcome != workloads.OutcomeLost ||
		got.EndedAt.IsZero() || !got.StartedAt.IsZero() || fixture.room(ctx, t, mine) != 0 {
		t.Errorf("got %s, %s, ended %s", got.State, got.Outcome, got.EndedAt)
	}

	if !got.OutputMissing || got.Stdout.State() != workloads.StreamMissing ||
		got.Stderr.State() != workloads.StreamMissing {
		t.Errorf("got the streams %+v and %+v", got.Stdout, got.Stderr)
	}

	checkNoMarker(t, fixture, start)

	// The worker's late end changes nothing.
	must(t, fixture.end(ctx, mine.claim(start), exited(0)))

	if after := fixture.read(ctx, t, start); after.Outcome != workloads.OutcomeLost {
		t.Errorf("a late end changed the outcome to %s", after.Outcome)
	}
}

// checkNoMarker expects a start whose row doesn't say whether the command ran.
func checkNoMarker(t *testing.T, fixture *lifecycle, start string) {
	t.Helper()

	var marker sql.NullBool

	must(t, fixture.database.QueryRowContext(t.Context(),
		"SELECT had_creation_marker FROM workload_starts WHERE id=$1",
		fixture.key("workload_start", start)).Scan(&marker))

	if marker.Valid {
		t.Error("the server says whether the command of a lost start ran")
	}
}

// An outcome that came before stays, and the start ends with it.
func checkLostAfterOutcome(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start := fixture.claimed(ctx, t, mine)

	must(t, fixture.record(ctx, mine.claim(start), exited(0)))
	fixture.deliver(ctx, t, mine.complete(fixture.control(ctx, t, mine)))

	got := fixture.read(ctx, t, start)
	if got.State != workloads.StartEnded || got.Outcome != workloads.OutcomeSucceeded ||
		got.Stdout.State() != workloads.StreamMissing {
		t.Errorf("got %s, %s, stdout %s", got.State, got.Outcome, got.Stdout.State())
	}
}

// A report that overtakes the message with the end still has the start, so the
// outcome is the worker's.
func checkReportOvertakesEnd(t *testing.T, fixture *lifecycle) {
	t.Helper()

	ctx := t.Context()
	mine := fixture.worker(t)
	start := fixture.claimed(ctx, t, mine)
	ending := running(start, workloads.PhaseEnding, atHour(second))

	fixture.deliver(ctx, t, mine.complete(fixture.control(ctx, t, mine), ending))
	must(t, fixture.end(ctx, mine.claim(start), exited(1)))
	fixture.deliver(ctx, t, mine.complete(fixture.control(ctx, t, mine)))

	got := fixture.read(ctx, t, start)
	if got.Outcome != workloads.OutcomeFailed || !got.StartedAt.Equal(atHour(second)) ||
		got.OutputMissing {
		t.Errorf("got %s, started %s, missing %t", got.Outcome, got.StartedAt, got.OutputMissing)
	}
}

// standIn is a worker that keeps the rules: a start is in its reports from
// before its claim until the server has confirmed its end, and each report
// repeats the control number that the worker had stored when it made it.
type standIn struct {
	fixture *lifecycle
	member  *testWorker
	stored  int64
	// has are the starts that the worker still has, and gone those whose ends it
	// sent or that it lost.
	has   map[string]bool
	ended map[string]bool
	// sent are the reports that are on their way, in any order.
	sent []workloads.Report
}

// Over any order of claims, reports and ends, with lost messages and answers, a
// start that the worker still has never gets lost, and one that it no longer has
// ends.
func checkStandIn(t *testing.T, fixture *lifecycle) {
	t.Helper()

	rapid.Check(t, func(run *rapid.T) {
		model := &standIn{
			fixture: fixture, member: fixture.worker(t), stored: 0,
			has: map[string]bool{}, ended: map[string]bool{}, sent: nil,
		}

		run.Repeat(map[string]func(*rapid.T){
			"claim":   func(run *rapid.T) { model.claim(t, run) },
			"compose": func(run *rapid.T) { model.compose(run) },
			"deliver": func(run *rapid.T) { model.arrive(t, run) },
			"end":     func(run *rapid.T) { model.end(t, run) },
			"forget":  func(run *rapid.T) { delete(model.has, model.pick(run)) },
			"":        func(run *rapid.T) { model.check(t, run) },
		})

		model.settle(t, run)
	})
}

func (s *standIn) pick(run *rapid.T) string {
	if len(s.has) == 0 {
		run.Skip("the worker has no start")
	}

	return rapid.SampledFrom(slices.Sorted(maps.Keys(s.has))).Draw(run, "start")
}

func (s *standIn) claim(t *testing.T, run *rapid.T) {
	t.Helper()

	start := s.fixture.start(run.Context(), t)
	s.has[start] = true
	expect(run, "claim", ClaimStart(run.Context(), s.fixture.database,
		s.fixture.key("workload_start", start), s.member.key, claimNumber), nil)
}

// compose makes a report. One that isn't complete can leave any start out.
func (s *standIn) compose(run *rapid.T) {
	complete := rapid.Bool().Draw(run, "complete")

	var starts []workloads.StartReport

	for _, start := range slices.Sorted(maps.Keys(s.has)) {
		if complete || rapid.Bool().Draw(run, "listed") {
			starts = append(starts, entry(start))
		}
	}

	report := s.member.complete(s.stored, starts...)
	report.Complete = complete
	s.sent = append(s.sent, report)
}

// arrive delivers one of the reports on their way. The worker can lose the
// answer, and then doesn't store its control number.
func (s *standIn) arrive(t *testing.T, run *rapid.T) {
	t.Helper()

	if len(s.sent) == 0 {
		run.Skip("no report is on its way")
	}

	index := rapid.IntRange(0, len(s.sent)-1).Draw(run, "report")
	report := s.sent[index]
	s.sent = slices.Delete(s.sent, index, index+1)
	expect(run, "report", s.fixture.records.SaveWorkerReport(run.Context(), report), nil)

	if rapid.Bool().Draw(run, "answer arrives") {
		s.learn(run, report)
	}
}

func (s *standIn) learn(run *rapid.T, report workloads.Report) {
	answer, err := s.fixture.records.ReportAnswer(run.Context(), report)
	expect(run, "answer", err, nil)

	s.stored = max(s.stored, answer.Control)
}

// end sends the end of a start. The worker keeps the start until it has the
// answer.
func (s *standIn) end(t *testing.T, run *rapid.T) {
	t.Helper()

	start := s.pick(run)
	expect(run, "end", s.fixture.end(run.Context(), s.member.claim(start), exited(0)), nil)
	s.ended[start] = true

	if rapid.Bool().Draw(run, "answer arrives") {
		delete(s.has, start)
	}
}

func (s *standIn) check(t *testing.T, run *rapid.T) {
	t.Helper()

	for start := range s.has {
		got := s.fixture.read(run.Context(), t, start)
		if got.Outcome == workloads.OutcomeLost {
			run.Fatalf("a start that the worker has is lost")
		}
	}

	for start := range s.ended {
		got := s.fixture.read(run.Context(), t, start)
		if got.Outcome != workloads.OutcomeSucceeded {
			run.Fatalf("an ended start got another outcome")
		}
	}
}

// settle lets the worker learn the newest number, and report once more. Every
// start that it no longer has is then over, and no other one.
func (s *standIn) settle(t *testing.T, run *rapid.T) {
	t.Helper()

	first := s.member.complete(s.stored, slices.Collect(maps.Values(s.entries()))...)
	first.Complete = false
	expect(run, "report", s.fixture.records.SaveWorkerReport(run.Context(), first), nil)
	s.learn(run, first)

	last := s.member.complete(s.stored, slices.Collect(maps.Values(s.entries()))...)
	expect(run, "report", s.fixture.records.SaveWorkerReport(run.Context(), last), nil)
	s.check(t, run)

	// The worker can still wait for the answer to an end.
	open := 0

	for start := range s.has {
		if !s.ended[start] {
			open++
		}
	}

	if taken := s.fixture.room(run.Context(), t, s.member); taken != open {
		run.Fatalf("%d starts take room, and %d of the worker's aren't over", taken, open)
	}
}

func (s *standIn) entries() map[string]workloads.StartReport {
	all := map[string]workloads.StartReport{}
	for start := range s.has {
		all[start] = entry(start)
	}

	return all
}
