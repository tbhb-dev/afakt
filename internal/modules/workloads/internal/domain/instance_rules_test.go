// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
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

		record.TerminationRequestedAt = now()
		if domain.Claimable(record) {
			t.Errorf("%s takes a claim after a request to terminate it", state)
		}
	}

	var unknown workloads.WorkloadRecord

	unknown.State = workloads.State("unknown")
	if !domain.Claimable(unknown) {
		t.Error("unknown state without termination request should be claimable")
	}
}

// A claim keeps the workload's first claim and a state past provisioning.
func TestClaimInstance(t *testing.T) {
	t.Parallel()

	var (
		claim  workloads.Claim
		record workloads.WorkloadRecord
		given  domain.InstanceRecord
	)

	claim.WorkerID, claim.Run = "w", 2
	record.State, record.FirstClaimedAt = workloads.WorkloadRunning, time.Unix(1, 0)

	instance, after := domain.ClaimInstance(given, record, claim, 7, now())
	if after.State != workloads.WorkloadRunning || !after.FirstClaimedAt.Equal(time.Unix(1, 0)) ||
		after.WorkerID != "w" || !instance.Deadline.IsZero() {
		t.Errorf("got %+v and %+v", instance, after)
	}

	var want workloads.Receipt

	want.Control, want.Run, want.ClaimedAt = 7, 2, now()
	if got := instance.Receipt(); !reflect.DeepEqual(got, want) {
		t.Errorf("receipt %+v", got)
	}

	record.State = workloads.WorkloadExited

	_, after = domain.ClaimInstance(given, record, claim, 1, now())
	if after.State != workloads.WorkloadProvisioning {
		t.Errorf("an exited workload became %s", after.State)
	}
}

func TestClaimInstanceFresh(t *testing.T) {
	t.Parallel()

	var (
		claim    workloads.Claim
		fresh    workloads.WorkloadRecord
		instance domain.InstanceRecord
	)

	claim.WorkerID, claim.Run = "w", 2
	fresh.State = workloads.WorkloadWaiting
	instance.ActiveDeadline, instance.StopRequestedAt = time.Minute, now()

	claimedFresh, afterFresh := domain.ClaimInstance(instance, fresh, claim, 3, now())
	if !afterFresh.FirstClaimedAt.Equal(now()) ||
		afterFresh.State != workloads.WorkloadProvisioning ||
		!claimedFresh.Deadline.Equal(now().Add(time.Minute)) ||
		!claimedFresh.Receipt().Stopped {
		t.Errorf("fresh claim: %+v and %+v", claimedFresh, afterFresh)
	}
}

func reserved() domain.InstanceRecord {
	var instance domain.InstanceRecord

	instance.ID, instance.State, instance.Reservation = "s", workloads.InstanceReserved, 2
	instance.ReservedAt = now()

	return instance
}

// Liveness: each failed try of a refused instance waits longer.
func TestRefuseInstance(t *testing.T) {
	t.Parallel()

	instance := reserved()
	for _, delay := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		instance = domain.RefuseInstance(instance, "name", domain.DiskFull, "text\n", now())
		if instance.State != workloads.InstanceWithdrawn ||
			!instance.RetryAfter.Equal(now().Add(delay)) ||
			instance.RefusedBy != "name" ||
			instance.RefusalMessage != "text" {
			t.Fatalf("after %d: %+v", instance.Refusals, instance.Instance)
		}

		instance.State = workloads.InstanceReserved
	}

	permanent := domain.RefuseInstance(instance, "name", domain.ImageNotFound, "", now())
	if permanent.State != workloads.InstanceEnded || permanent.Refusals != 3 {
		t.Errorf("got %+v", permanent.Instance)
	}

	if got := domain.Withdraw(claimed()); got.State != workloads.InstanceClaimed {
		t.Errorf("a claimed instance was withdrawn: %s", got.State)
	}
}

func later() time.Time { return now().Add(domain.ContentWriteTime) }

// Safety: a listing of another reservation says nothing about this one.
func TestReservationOf(t *testing.T) {
	t.Parallel()

	var worker domain.WorkerRow

	instance := reserved()
	instance.ProgressedAt, instance.ListedReservation = now(), 1
	worker.ReportedAt = later()

	if got := domain.ReservationOf(instance, worker); !got.ProgressedAt.IsZero() {
		t.Errorf("another reservation's listing counts: %+v", got)
	}

	instance.ListedReservation = 2
	if got := domain.ReservationOf(instance, worker); !got.ProgressedAt.Equal(now()) {
		t.Errorf("the listing is lost: %+v", got)
	}
}

const endedCase = "ended"

func TestStop(t *testing.T) {
	t.Parallel()

	stopped, ended := reserved(), reserved()
	stopped.StopRequestedAt, ended.State = now(), workloads.InstanceEnded

	for name, test := range map[string]struct {
		instance domain.InstanceRecord
		want     domain.StopAction
	}{
		"reserved": {reserved(), domain.StopEnds},
		"claimed":  {claimed(), domain.StopMarks},
		"stopped":  {stopped, domain.StopNothing},
		endedCase:  {ended, domain.StopNothing},
	} {
		if got := domain.StopOf(test.instance, time.Second); got != test.want {
			t.Errorf("%s: %d", name, got)
		}
	}

	marked := domain.MarkStop(claimed(), 4, workloads.Interrupt, time.Second, now())
	if marked.State != workloads.InstanceClaimed || marked.StopControl != 4 ||
		*marked.Grace != time.Second || marked.StopReason != domain.RequestedStop {
		t.Errorf("got %+v", marked)
	}
}

// Safety: a later stop only brings the KILL nearer. It keeps the first one's
// signal and time, and takes a new control number, so that the worker learns of it.
func TestShorterStop(t *testing.T) {
	t.Parallel()

	marked := domain.MarkStop(claimed(), 4, workloads.Interrupt, 10*time.Second, now())

	for _, row := range []struct {
		grace time.Duration
		want  domain.StopAction
	}{
		{0, domain.StopShortens},
		{9 * time.Second, domain.StopShortens},
		{10 * time.Second, domain.StopNothing},
		{time.Minute, domain.StopNothing},
	} {
		if got := domain.StopOf(marked, row.grace); got != row.want {
			t.Errorf("%s: %d", row.grace, got)
		}
	}

	ended := marked
	ended.State = workloads.InstanceEnded

	unmarked := marked
	unmarked.Grace = nil

	if domain.StopOf(ended, 0) != domain.StopNothing ||
		domain.StopOf(unmarked, 0) != domain.StopNothing {
		t.Error("an ended instance, or one without a grace, took a shorter stop")
	}

	after := domain.ShortenStop(marked, 7, time.Second)
	if after.StopControl != 7 || *after.Grace != time.Second ||
		after.StopSignal != workloads.Interrupt || !after.StopRequestedAt.Equal(marked.StopRequestedAt) ||
		*marked.Grace != 10*time.Second {
		t.Errorf("got %+v", after)
	}
}

func repeated(complete bool, control int64) workloads.Report {
	var report workloads.Report

	report.Complete = complete
	if control > 0 {
		report.Control = &control
	}

	return report
}

// Safety: a report loses only a claimed instance whose claim it knows of.
func TestCoveredBy(t *testing.T) {
	t.Parallel()

	instance := claimed()
	instance.ClaimControl = 3

	for name, test := range map[string]struct {
		report workloads.Report
		want   bool
	}{
		"complete":       {repeated(true, 3), true},
		"incomplete":     {repeated(false, 3), false},
		"no number":      {repeated(true, 0), false},
		"before a claim": {repeated(true, 2), false},
	} {
		if got := domain.CoveredBy(instance, test.report); got != test.want {
			t.Errorf("%s: %t", name, got)
		}
	}

	if domain.CoveredBy(reserved(), repeated(true, 3)) {
		t.Error("a reserved instance is lost")
	}

	noControl := claimed()
	if domain.CoveredBy(noControl, repeated(true, 3)) {
		t.Error("an instance without claim control is lost")
	}
}

func listing(id string, reservation int64) workloads.InstanceReport {
	var entry workloads.InstanceReport

	entry.ID, entry.Reservation = id, reservation

	return entry
}

func progressed(reservation int64, progress *int64) workloads.InstanceReport {
	entry := listing("s", reservation)
	entry.Progress = progress

	return entry
}

func started(at time.Time) workloads.InstanceReport {
	entry := listing("s", 0)
	entry.StartedAt = at

	return entry
}

func TestApplyEntry(t *testing.T) {
	t.Parallel()

	one, two := int64(1), int64(2)
	listed, ended := reserved(), claimed()
	listed.ListedReservation, listed.Progress = 2, &one
	ended.State = workloads.InstanceEnded

	alreadyStarted := claimed()
	alreadyStarted.StartedAt = now()

	heldInstance, waitingInstance := claimed(), claimed()
	withdrawnInstance, unknownInstance := claimed(), claimed()
	heldInstance.State, waitingInstance.State = workloads.InstanceHeld, workloads.InstanceWaiting
	withdrawnInstance.State = workloads.InstanceWithdrawn
	unknownInstance.State = workloads.InstanceState("unknown")

	for name, test := range map[string]struct {
		instance domain.InstanceRecord
		entry    workloads.InstanceReport
		changes  bool
	}{
		"first listing":        {reserved(), progressed(2, nil), true},
		"another reservation":  {reserved(), progressed(1, nil), false},
		"further":              {listed, progressed(2, &two), true},
		"no further":           {listed, progressed(2, &one), false},
		"without a number":     {listed, progressed(2, nil), false},
		"claimed, not started": {claimed(), started(time.Time{}), false},
		"claimed, started":     {claimed(), started(now()), true},
		"already started":      {alreadyStarted, started(now().Add(time.Second)), false},
		"held":                 {heldInstance, started(now()), false},
		"waiting":              {waitingInstance, started(now()), false},
		"withdrawn":            {withdrawnInstance, started(now()), false},
		"unknown":              {unknownInstance, started(now()), false},
		endedCase:              {ended, started(now()), false},
	} {
		after, changed := domain.ApplyEntry(test.instance, test.entry, now())
		if changed != test.changes || !changed && !reflect.DeepEqual(after, test.instance) {
			t.Errorf("%s: %t, %+v", name, changed, after)
		}
	}
}

// The stops come in the order of their numbers, and each unknown entry gets one.
func TestAnswerStops(t *testing.T) {
	t.Parallel()

	grace := time.Second
	first, second, running := claimed(), claimed(), claimed()
	first.ID, first.StopRequestedAt, first.StopControl, first.Grace = "a", now(), 2, &grace
	second.ID, second.StopRequestedAt, second.StopControl = "b", now(), 1
	running.ID, running.Reservation = "c", 1

	got := domain.AnswerStops(
		[]domain.InstanceRecord{first, second, running},
		[]workloads.InstanceReport{
			listing("c", 1),
			listing("c", 2),
			listing("d", 1),
			listing("d", 1),
		},
	)

	ids := make([]string, 0, len(got))
	for _, stop := range got {
		ids = append(ids, stop.InstanceID)
	}

	if len(got) != 4 || !slices.Equal(ids, []string{"b", "a", "c", "d"}) ||
		got[1].Grace != time.Second || got[0].Grace != workloads.DefaultTerminationGrace ||
		!got[2].Unknown || got[0].Unknown {
		t.Errorf("got %+v", got)
	}
}

func TestAnswerOffers(t *testing.T) {
	t.Parallel()

	offer := reserved()
	offer.ReservationControl = 5
	stopped := reserved()
	stopped.StopRequestedAt = now()

	got := domain.AnswerOffers([]domain.InstanceRecord{offer, stopped, claimed()})
	want := []workloads.Offer{{InstanceID: "s", Reservation: 2, Number: 5}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

type placement struct {
	standing domain.Standing
	stored   *workloads.StoredPart
	stream   workloads.Output
	done     bool
	want     error
}

func storedPart(size int64, digest string) *workloads.StoredPart {
	stored := new(workloads.StoredPart)
	stored.Size, stored.Digest = size, digest

	return stored
}

func stream(size int64, sealed, missing bool) workloads.Output {
	var output workloads.Output

	output.Size, output.Sealed, output.Missing = size, sealed, missing

	return output
}

func placements() map[string]placement {
	same, other := storedPart(2, "d"), storedPart(2, "e")
	empty, next := stream(0, false, false), stream(4, false, false)

	return map[string]placement{
		"next":        {domain.Holds, nil, next, false, nil},
		"not held":    {domain.NotHeld, same, empty, false, workloads.ErrOutputRefused},
		"stored":      {domain.Repeats, same, empty, true, nil},
		"other bytes": {domain.Holds, other, empty, false, workloads.ErrOutputConflict},
		"other size": {
			domain.Holds,
			storedPart(1, "d"),
			empty,
			false,
			workloads.ErrOutputConflict,
		},
		endedCase: {domain.Repeats, nil, empty, false, workloads.ErrOutputRefused},
		"sealed":  {domain.Holds, nil, stream(0, true, false), true, nil},
		"missing": {domain.Holds, nil, stream(0, false, true), true, nil},
		"a gap": {
			domain.Holds,
			nil,
			stream(1, false, false),
			false,
			workloads.ErrOutputConflict,
		},
	}
}

func TestPlacePart(t *testing.T) {
	t.Parallel()

	var part workloads.OutputPart

	part.Offset, part.Size, part.Digest = 4, 2, "d"

	for name, test := range placements() {
		answer, done, err := domain.PlacePart(part, test.standing, test.stored, test.stream)
		if done != test.done || !errors.Is(err, test.want) {
			t.Errorf("%s: %+v, %t, %v", name, answer, done, err)
		}
	}
}

func sized(size int64) workloads.OutputPart {
	var part workloads.OutputPart

	part.Size = size

	return part
}

func taken(parts, stored, writing int64) domain.OutputUsage {
	return domain.OutputUsage{Parts: parts, Stored: stored, Writing: writing}
}

// Safety: no part goes past a limit of its stream or its instance.
func TestFitsOutput(t *testing.T) {
	t.Parallel()

	part, none := sized(1), taken(0, 0, 0)

	if !domain.FitsOutput(part, none, domain.MaxOutputStreamSize-1) {
		t.Error("the last byte of a stream doesn't fit")
	}

	for name, over := range map[string]bool{
		"part":     domain.FitsOutput(sized(domain.MaxOutputPartSize+1), none, 0),
		"parts":    domain.FitsOutput(part, taken(domain.MaxOutputStreamParts, 0, 0), 0),
		"stream":   domain.FitsOutput(part, none, domain.MaxOutputStreamSize),
		"instance": domain.FitsOutput(part, taken(0, domain.MaxOutputInstanceSize-1, 1), 0),
	} {
		if over {
			t.Errorf("past the limit of the %s", name)
		}
	}
}

// onWorker is a claimed instance of a worker.
func onWorker(worker string) domain.InstanceRecord {
	instance := claimed()
	instance.WorkerID = worker

	return instance
}

func TestHeldOn(t *testing.T) {
	t.Parallel()

	var here, gone, lost, elsewhere workloads.WorkloadRecord

	here.WorkerID, gone.WorkerID, lost.WorkerID = "w", "w", "w"
	gone.State, lost.State = workloads.WorkloadTerminated, workloads.WorkloadLost
	mine, theirs, waiting := onWorker("w"), onWorker("x"), reserved()
	waiting.WorkerID = "w"

	if !domain.HeldOn(here, nil, "w") || domain.HeldOn(gone, &mine, "w") ||
		domain.HeldOn(lost, &mine, "w") || !domain.HeldOn(elsewhere, &mine, "w") ||
		domain.HeldOn(elsewhere, &theirs, "w") || domain.HeldOn(elsewhere, &waiting, "w") ||
		domain.HeldOn(elsewhere, nil, "w") {
		t.Error("held on the wrong workloads")
	}
}

func TestRemovalEnding(t *testing.T) {
	t.Parallel()

	waiting := reserved()
	waiting.WorkerID = "w"

	for name, test := range map[string]struct {
		instance domain.InstanceRecord
		goes     bool
		want     workloads.Outcome
		ends     bool
	}{
		"claimed here":           {onWorker("w"), true, workloads.OutcomeLost, true},
		"waits for it":           {waiting, false, workloads.OutcomeFailed, true},
		"goes with its workload": {reserved(), true, workloads.OutcomeFailed, true},
		"another's":              {onWorker("x"), false, "", false},
	} {
		ending, ends := domain.RemovalEnding(test.instance, "w", test.goes)
		if ends != test.ends {
			t.Errorf("%s: %t", name, ends)
		}

		if ends && endOf(t, test.instance, ending).Outcome != test.want {
			t.Errorf("%s: wrong outcome", name)
		}
	}
}
