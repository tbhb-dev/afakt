// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Safety: a workload that somebody wants to terminate takes no claim.
func TestClaimable(t *testing.T) {
	t.Parallel()

	for state, want := range map[workloads.State]bool{
		workloads.WorkloadWaiting: true, workloads.WorkloadProvisioning: true,
		workloads.WorkloadCreated: true, workloads.WorkloadRunning: true,
		workloads.WorkloadExited: true, workloads.WorkloadTerminating: false,
		workloads.WorkloadTerminated: false, workloads.WorkloadLost: false,
		workloads.WorkloadQuarantined: false,
	} {
		var record workloads.WorkloadRecord

		record.State = state
		if got := domain.Claimable(record); got != want {
			t.Errorf("%s: %t", state, got)
		}

		record.TerminationRequestedAt = now
		if domain.Claimable(record) {
			t.Errorf("%s takes a claim after a request to terminate it", state)
		}
	}
}

// A claim keeps the workload's first claim and a state past provisioning.
func TestClaimStart(t *testing.T) {
	t.Parallel()

	claim := workloads.Claim{WorkerID: "w", Run: 2}

	var record workloads.WorkloadRecord

	record.State, record.FirstClaimedAt = workloads.WorkloadRunning, time.Unix(1, 0)
	start, after := domain.ClaimStart(domain.StartRecord{}, record, claim, 7, now)

	if after.State != workloads.WorkloadRunning || !after.FirstClaimedAt.Equal(time.Unix(1, 0)) ||
		after.WorkerID != "w" || !start.Deadline.IsZero() {
		t.Errorf("got %+v and %+v", start, after)
	}

	want := workloads.Receipt{Control: 7, Run: 2, ClaimedAt: now}
	if got := start.Receipt(); got != want {
		t.Errorf("receipt %+v", got)
	}

	record.State = workloads.WorkloadExited

	_, after = domain.ClaimStart(domain.StartRecord{}, record, claim, 1, now)
	if after.State != workloads.WorkloadProvisioning {
		t.Errorf("an exited workload became %s", after.State)
	}
}

func reserved() domain.StartRecord {
	var start domain.StartRecord

	start.ID, start.State, start.Reservation = "s", workloads.StartReserved, 2
	start.ReservedAt = now

	return start
}

// Liveness: each failed try of a refused start waits longer.
func TestRefuseStart(t *testing.T) {
	t.Parallel()

	start := reserved()
	for _, delay := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		start = domain.RefuseStart(start, "name", domain.DiskFull, "text\n", now)
		if start.State != workloads.StartWithdrawn || !start.RetryAfter.Equal(now.Add(delay)) ||
			start.RefusedBy != "name" || start.RefusalMessage != "text" {
			t.Fatalf("after %d: %+v", start.Refusals, start.Start)
		}

		start.State = workloads.StartReserved
	}

	permanent := domain.RefuseStart(start, "name", domain.ImageNotFound, "", now)
	if permanent.State != workloads.StartEnded || permanent.Refusals != 3 {
		t.Errorf("got %+v", permanent.Start)
	}

	if got := domain.Withdraw(claimed()); got.State != workloads.StartClaimed {
		t.Errorf("a claimed start was withdrawn: %s", got.State)
	}
}

// Safety: a listing of another reservation says nothing, and only an answering
// queue makes a start unlisted.
func TestTakeBack(t *testing.T) {
	t.Parallel()

	start := reserved()
	start.ProgressedAt, start.ListedReservation = now, 1
	worker := domain.WorkerRow{ReportedAt: now.Add(domain.ContentWriteTime)}

	if got := domain.ReservationOf(start, worker); !got.ProgressedAt.IsZero() {
		t.Errorf("another reservation's listing counts: %+v", got)
	}

	start.ListedReservation = 2
	if got := domain.ReservationOf(start, worker); !got.ProgressedAt.Equal(now) {
		t.Errorf("the listing is lost: %+v", got)
	}

	unlisted := domain.ReservationOf(reserved(), worker)
	later := now.Add(domain.ContentWriteTime)

	for answering, want := range map[time.Time]workloads.Verdict{
		{}: workloads.Keeps, later: workloads.Keeps, now: workloads.Unlisted,
	} {
		if got := domain.TakeBack(unlisted, later, now, answering); got != want {
			t.Errorf("answering since %s: %d, want %d", answering, got, want)
		}
	}
}

func TestStop(t *testing.T) {
	t.Parallel()

	stopped, ended := reserved(), reserved()
	stopped.StopRequestedAt, ended.State = now, workloads.StartEnded

	for name, test := range map[string]struct {
		start domain.StartRecord
		want  domain.StopAction
	}{
		"reserved": {reserved(), domain.StopEnds},
		"claimed":  {claimed(), domain.StopMarks},
		"stopped":  {stopped, domain.StopNothing},
		"ended":    {ended, domain.StopNothing},
	} {
		if got := domain.StopOf(test.start); got != test.want {
			t.Errorf("%s: %d", name, got)
		}
	}

	marked := domain.MarkStop(claimed(), 4, time.Second, now)
	if marked.State != workloads.StartClaimed || marked.StopControl != 4 || *marked.Grace != time.Second ||
		marked.StopReason != domain.RequestedStop {
		t.Errorf("got %+v", marked)
	}
}

// Safety: a report loses only a claimed start whose claim it knows of, and its
// entries change only what's theirs.
func TestReportRules(t *testing.T) {
	t.Parallel()

	start := claimed()
	start.ClaimControl = 3
	control, before := int64(3), int64(2)

	for name, test := range map[string]struct {
		report workloads.Report
		want   bool
	}{
		"complete":       {workloads.Report{Complete: true, Control: &control}, true},
		"incomplete":     {workloads.Report{Control: &control}, false},
		"no number":      {workloads.Report{Complete: true}, false},
		"before a claim": {workloads.Report{Complete: true, Control: &before}, false},
	} {
		if got := domain.CoveredBy(start, test.report); got != test.want {
			t.Errorf("%s: %t", name, got)
		}
	}

	if domain.CoveredBy(reserved(), workloads.Report{Complete: true, Control: &control}) {
		t.Error("a reserved start is lost")
	}
}

func TestApplyEntry(t *testing.T) {
	t.Parallel()

	one, two := int64(1), int64(2)
	listed := reserved()
	listed.ListedReservation, listed.Progress = 2, &one

	for name, test := range map[string]struct {
		start   domain.StartRecord
		entry   workloads.StartReport
		changes bool
	}{
		"first listing":        {reserved(), workloads.StartReport{Reservation: 2}, true},
		"another reservation":  {reserved(), workloads.StartReport{Reservation: 1}, false},
		"further":              {listed, workloads.StartReport{Reservation: 2, Progress: &two}, true},
		"no further":           {listed, workloads.StartReport{Reservation: 2, Progress: &one}, false},
		"without a number":     {listed, workloads.StartReport{Reservation: 2}, false},
		"claimed, not started": {claimed(), workloads.StartReport{}, false},
		"claimed, started":     {claimed(), workloads.StartReport{StartedAt: now}, true},
		"ended": {
			func() domain.StartRecord {
				s := claimed()
				s.State = workloads.StartEnded

				return s
			}(),
			workloads.StartReport{StartedAt: now},
			false,
		},
	} {
		after, changed := domain.ApplyEntry(test.start, test.entry, now)
		if changed != test.changes || !changed && !reflect.DeepEqual(after, test.start) {
			t.Errorf("%s: %t, %+v", name, changed, after)
		}
	}
}

// The stops come in the order of their numbers, and each unknown entry gets one.
func TestAnswerStops(t *testing.T) {
	t.Parallel()

	grace := time.Second
	first, second, running := claimed(), claimed(), claimed()
	first.ID, first.StopRequestedAt, first.StopControl, first.Grace = "a", now, 2, &grace
	second.ID, second.StopRequestedAt, second.StopControl = "b", now, 1
	running.ID, running.Reservation = "c", 1

	unknown := workloads.StartReport{ID: "d", Reservation: 1}
	got := domain.AnswerStops(
		[]domain.StartRecord{first, second, running},
		[]workloads.StartReport{{ID: "c", Reservation: 1}, {ID: "c", Reservation: 2}, unknown, unknown},
	)

	ids := []string{}
	for _, stop := range got {
		ids = append(ids, stop.StartID)
	}

	if len(got) != 4 || !slices.Equal(ids, []string{"b", "a", "c", "d"}) || got[1].Grace != time.Second ||
		got[0].Grace != workloads.DefaultTerminationGrace || !got[2].Unknown || got[0].Unknown {
		t.Errorf("got %+v", got)
	}
}

func TestPlacePart(t *testing.T) {
	t.Parallel()

	part := workloads.OutputPart{Offset: 4, Size: 2, Digest: "d"}
	same := &workloads.StoredPart{Size: 2, Digest: "d"}
	other := &workloads.StoredPart{Size: 2, Digest: "e"}

	for name, test := range map[string]struct {
		standing domain.Standing
		stored   *workloads.StoredPart
		stream   workloads.Output
		done     bool
		want     error
	}{
		"next":                {domain.Holds, nil, workloads.Output{Size: 4}, false, nil},
		"not held":            {domain.NotHeld, same, workloads.Output{}, false, workloads.ErrOutputRefused},
		"stored":              {domain.Repeats, same, workloads.Output{}, true, nil},
		"other bytes":         {domain.Holds, other, workloads.Output{}, false, workloads.ErrOutputConflict},
		"ended":               {domain.Repeats, nil, workloads.Output{}, false, workloads.ErrOutputRefused},
		"sealed":              {domain.Holds, nil, workloads.Output{Sealed: true}, true, nil},
		"missing":             {domain.Holds, nil, workloads.Output{Missing: true}, true, nil},
		"a gap":               {domain.Holds, nil, workloads.Output{Size: 1}, false, workloads.ErrOutputConflict},
		"another size stored": {domain.Holds, &workloads.StoredPart{Size: 1, Digest: "d"}, workloads.Output{}, false, workloads.ErrOutputConflict},
	} {
		answer, done, err := domain.PlacePart(part, test.standing, test.stored, test.stream)
		if done != test.done || err != test.want { //nolint:errorlint // Each is the value itself.
			t.Errorf("%s: %+v, %t, %v", name, answer, done, err)
		}
	}
}

// Safety: no part goes past a limit of its stream or its start.
func TestFitsOutput(t *testing.T) {
	t.Parallel()

	part := workloads.OutputPart{Size: 1}
	usage := domain.OutputUsage{}

	if !domain.FitsOutput(part, usage, domain.MaxOutputStreamSize-1) {
		t.Error("the last byte of a stream doesn't fit")
	}

	for name, over := range map[string]bool{
		"part": domain.FitsOutput(workloads.OutputPart{Size: domain.MaxOutputPartSize + 1}, usage, 0),
		"parts": domain.FitsOutput(part,
			domain.OutputUsage{Parts: domain.MaxOutputStreamParts}, 0),
		"stream": domain.FitsOutput(part, usage, domain.MaxOutputStreamSize),
		"start": domain.FitsOutput(part,
			domain.OutputUsage{Stored: domain.MaxOutputStartSize - 1, Writing: 1}, 0),
	} {
		if over {
			t.Errorf("past the limit of the %s", name)
		}
	}
}

func TestRemoval(t *testing.T) {
	t.Parallel()

	var here, gone, elsewhere workloads.WorkloadRecord

	here.WorkerID, gone.WorkerID = "w", "w"
	gone.State = workloads.WorkloadTerminated
	mine, theirs := claimed(), claimed()
	mine.WorkerID, theirs.WorkerID = "w", "x"

	if !domain.HeldOn(here, nil, "w") || domain.HeldOn(gone, &mine, "w") ||
		!domain.HeldOn(elsewhere, &mine, "w") || domain.HeldOn(elsewhere, &theirs, "w") ||
		domain.HeldOn(elsewhere, nil, "w") {
		t.Error("held on the wrong workloads")
	}

	waiting := reserved()
	waiting.WorkerID = "w"

	for name, test := range map[string]struct {
		start domain.StartRecord
		goes  bool
		want  workloads.Outcome
		ends  bool
	}{
		"claimed here":           {mine, true, workloads.OutcomeLost, true},
		"waits for it":           {waiting, false, workloads.OutcomeFailed, true},
		"goes with its workload": {reserved(), true, workloads.OutcomeFailed, true},
		"another's":              {theirs, false, "", false},
	} {
		ending, ends := domain.RemovalEnding(test.start, "w", test.goes)
		if ends != test.ends {
			t.Errorf("%s: %t", name, ends)
		}

		if ends {
			after, _ := domain.End(test.start, ending, now)
			if after.Outcome != test.want {
				t.Errorf("%s: %s", name, after.Outcome)
			}
		}
	}
}
