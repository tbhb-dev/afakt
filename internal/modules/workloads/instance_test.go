// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// everyFolder is each combination of what decides a folder's phase, result and
// room. Each has a deadline that has passed at the time 100.
func everyFolder() []workloads.Folder {
	var base workloads.Folder

	base.InstanceID, base.Reservation, base.Deadline = "instance", 3, time.Unix(50, 0)
	folders := []workloads.Folder{base}

	for _, change := range []func(*workloads.Folder){
		func(f *workloads.Folder) { f.Held = true },
		func(f *workloads.Folder) { f.Gone = true },
		func(f *workloads.Folder) { f.Marker = true },
		func(f *workloads.Folder) { f.Answer = "ended" },
		func(f *workloads.Folder) { f.StartedAt = time.Unix(100, 0) },
		func(f *workloads.Folder) { f.ExitCode, f.FinishedAt = new(3), time.Unix(200, 0) },
		func(f *workloads.Folder) { f.FinishedAt = time.Unix(200, 0) }, // A loss.
		func(f *workloads.Folder) {
			f.Cause = &workloads.Cause{At: time.Unix(150, 0), Reason: workloads.StoppedReason, Grace: 0}
		},
		func(f *workloads.Folder) {
			f.Cause = &workloads.Cause{At: time.Unix(250, 0), Reason: workloads.StoppedReason, Grace: 0}
		},
		func(f *workloads.Folder) { f.Unclaimed = true },
		func(f *workloads.Folder) { f.Claimed = true },
		func(f *workloads.Folder) { f.Unbooted = true },
	} {
		for _, folder := range folders {
			change(&folder)

			// A virtual machine that a supervisor holds isn't proven gone.
			if !folder.Held || !folder.Gone {
				folders = append(folders, folder)
			}
		}
	}

	return folders
}

func ended(folder workloads.Folder) bool {
	return folder.ExitCode != nil || !folder.FinishedAt.IsZero()
}

func waits(folder workloads.Folder) bool {
	return folder.Unclaimed || folder.Unbooted && folder.Cause == nil
}

// phaseOf is how far the instance in a folder is.
func phaseOf(folder workloads.Folder) workloads.Phase {
	switch {
	case folder.Cause != nil || ended(folder):
		return workloads.PhaseEnding
	case folder.Unclaimed:
		return workloads.PhasePreparing
	case folder.Unbooted:
		return workloads.PhaseStarting
	case !folder.Held:
		return workloads.PhaseEnding
	case !folder.StartedAt.IsZero():
		return workloads.PhaseRunning
	case folder.Marker || folder.Claimed:
		return workloads.PhaseStarting
	default:
		return workloads.PhasePreparing
	}
}

// outcomeOf is the exit code and the reason of a decided folder.
func outcomeOf(folder workloads.Folder) (*int, string) {
	switch {
	case stoppedFirst(folder):
		return nil, folder.Cause.Reason
	case folder.ExitCode != nil:
		return folder.ExitCode, ""
	case folder.Marker || ended(folder):
		return nil, workloads.LostReason
	default:
		return nil, workloads.NotStartedReason
	}
}

// stoppedFirst says whether the host's cause is why the instance ended. It isn't when
// the command may have run, and nobody knows how that went.
func stoppedFirst(folder workloads.Folder) bool {
	mayHaveRun := folder.Marker && folder.StartedAt.IsZero() && !ended(folder)

	return folder.Cause != nil && !mayHaveRun &&
		(folder.FinishedAt.IsZero() || !folder.FinishedAt.Before(folder.Cause.At))
}

// Safety: an instance stays in the reports until the server has had its last word and
// its virtual machine is gone, and each entry names it with its start time.
func TestFolderEntry(t *testing.T) {
	t.Parallel()

	for _, folder := range everyFolder() {
		entry := folder.Entry()

		if folder.Listed() == (folder.Gone && folder.Answer != "") {
			t.Fatalf("listed: %t for %+v", folder.Listed(), folder)
		}

		want := phaseOf(folder)
		if entry.ID != folder.InstanceID || entry.Reservation != folder.Reservation ||
			entry.Phase != want || !entry.StartedAt.Equal(folder.StartedAt) {
			t.Fatalf("entry %+v of %+v", entry, folder)
		}
	}
}

// A result has an exit code or a reason, and nothing is decided while the virtual
// machine may still run a main process without a status.
func TestFolderResult(t *testing.T) {
	t.Parallel()

	for _, folder := range everyFolder() {
		result, decided := folder.Result()
		if decided != (ended(folder) || folder.Gone && !waits(folder)) {
			t.Fatalf("decided: %t for %+v", decided, folder)
		}

		if !decided {
			continue
		}

		code, reason := outcomeOf(folder)
		if result.Reason != reason || result.ExitCode != code ||
			!result.StartedAt.Equal(folder.StartedAt) ||
			!result.FinishedAt.Equal(folder.FinishedAt) {
			t.Fatalf("result %+v of %+v", result, folder)
		}
	}
}

// Safety: a slot stays taken while a machine may run.
func TestFolderTakesRoom(t *testing.T) {
	t.Parallel()

	for _, folder := range everyFolder() {
		if folder.TakesRoom() != (!folder.Gone || folder.Answer == "" && waits(folder)) {
			t.Fatalf("takes room: %t for %+v", folder.TakesRoom(), folder)
		}
	}
}

// Safety: only an instance that can still run is over its deadline.
func TestFolderOverdue(t *testing.T) {
	t.Parallel()

	for _, folder := range everyFolder() {
		want := workloads.DeadlineReason
		if folder.Cause != nil || ended(folder) || folder.Answer != "" ||
			!folder.Held && !folder.Unbooted {
			want = ""
		}

		if got := folder.Overdue(time.Unix(100, 0)); got != want {
			t.Fatalf("overdue: %q, want %q for %+v", got, want, folder)
		}
	}
}

// A virtual machine that's gone without an exit code or a marker never got to
// the point where a command may run.
func TestFolderResultNotStarted(t *testing.T) {
	t.Parallel()

	var folder workloads.Folder

	folder.Gone = true

	result, decided := folder.Result()
	if !decided || result.Reason != workloads.NotStartedReason {
		t.Errorf("decided %t with reason %q", decided, result.Reason)
	}
}

// A marker without an exit code means that the main process is lost, and an exit
// code needs no reason.
func TestFolderResultAfterMarker(t *testing.T) {
	t.Parallel()

	var folder workloads.Folder

	folder.Marker = true

	if _, decided := folder.Result(); decided {
		t.Error("decided before the virtual machine is gone")
	}

	folder.Gone = true

	result, decided := folder.Result()
	if !decided || result.Reason != workloads.LostReason {
		t.Errorf("without an exit code: decided %t with reason %q", decided, result.Reason)
	}

	folder.ExitCode = new(3)

	result, decided = folder.Result()
	if !decided || result.Reason != "" || result.ExitCode != folder.ExitCode {
		t.Errorf("with an exit code: decided %t, result %+v", decided, result)
	}
}

// A held instance is preparing, then starting at its marker, running once its instance
// time is known, and ending once it has an exit code.
func TestFolderEntryPhases(t *testing.T) {
	t.Parallel()

	var folder workloads.Folder

	folder.Held = true

	if got := folder.Entry().Phase; got != workloads.PhasePreparing {
		t.Errorf("without a marker: %q", got)
	}

	folder.Marker = true

	if got := folder.Entry().Phase; got != workloads.PhaseStarting {
		t.Errorf("with a marker: %q", got)
	}

	folder.StartedAt = time.Unix(100, 0)

	if got := folder.Entry().Phase; got != workloads.PhaseRunning {
		t.Errorf("with a start time: %q", got)
	}

	folder.ExitCode = new(3)

	if got := folder.Entry().Phase; got != workloads.PhaseEnding {
		t.Errorf("with an exit code: %q", got)
	}
}

// An instance whose virtual machine is gone stays listed until the server has had its
// last word.
func TestFolderListedUntilAnswered(t *testing.T) {
	t.Parallel()

	var folder workloads.Folder

	folder.Gone = true

	if !folder.Listed() {
		t.Error("not listed without an answer")
	}

	folder.Answer = "ended"

	if folder.Listed() {
		t.Error("listed after the answer")
	}
}

// Only a stop with a number beyond the known one is new.
func TestNewSince(t *testing.T) {
	t.Parallel()

	var known, unknown workloads.Stop

	known.Number = 2
	answer := workloads.Answer{
		Replaced: false,
		Control:  2,
		Stops:    []workloads.Stop{unknown, known},
		Reserved: nil,
	}

	if !answer.NewSince(0) || !answer.NewSince(1) || answer.NewSince(2) {
		t.Error("wrong answer about what's new")
	}

	offered := workloads.Answer{
		Replaced: false,
		Control:  2,
		Stops:    nil,
		Reserved: []workloads.Offer{{InstanceID: "s", Reservation: 1, Number: 2}},
	}
	if !offered.NewSince(1) || offered.NewSince(2) {
		t.Error("wrong answer about new reserved offers")
	}
}

func TestJudge(t *testing.T) {
	t.Parallel()

	const tick = time.Nanosecond

	start := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	after := start.Add
	reported := func(last, progressed time.Time) workloads.Reservation {
		return workloads.Reservation{ReservedAt: start, ReportedAt: last, ProgressedAt: progressed}
	}

	var never time.Time

	for name, row := range map[string]struct {
		reservation   workloads.Reservation
		now, watching time.Time
		want          workloads.Verdict
	}{
		"silent just before": {reported(start, never), after(30 * time.Second), never, workloads.Keeps},
		"silent just after": {
			reported(start, never), after(30*time.Second + tick), never, workloads.Silent,
		},
		"unlisted just before": {
			reported(after(100*time.Second), never), after(2*time.Minute - tick), never, workloads.Keeps,
		},
		"unlisted just after": {
			reported(after(100*time.Second), never), after(2 * time.Minute), never, workloads.Unlisted,
		},
		"stalled just before": {
			reported(after(3*time.Minute), after(time.Minute)), after(3*time.Minute - tick), never,
			workloads.Keeps,
		},
		"stalled just after": {
			reported(after(3*time.Minute), after(time.Minute)), after(3 * time.Minute), never, workloads.Stalled,
		},
		"a download of ten minutes": {
			reported(after(10*time.Minute), after(9*time.Minute)), after(10 * time.Minute), never, workloads.Keeps,
		},
		"a server that was down": {
			reported(start, start), after(time.Hour), after(time.Hour), workloads.Keeps,
		},
		"still silent after the server is back": {
			reported(start, start), after(time.Hour + 31*time.Second), after(time.Hour), workloads.Silent,
		},
	} {
		if got := row.reservation.Judge(row.now, row.watching); got != row.want {
			t.Errorf("%s: got %d, want %d", name, got, row.want)
		}
	}
}

// Safety: no reservation goes before the server has watched for half a minute,
// and none of a worker that reports and gets further within the limit.
func TestJudgeKeeps(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)

	rapid.Check(t, func(run *rapid.T) {
		instant := func(label string) time.Time {
			return start.Add(time.Duration(rapid.IntRange(0, 600).Draw(run, label)) * time.Second)
		}
		reservation := workloads.Reservation{
			ReservedAt: instant("reserved"), ReportedAt: instant("reported"),
			ProgressedAt: instant("progressed"),
		}
		now, watching := instant("now"), instant("watching")
		verdict := reservation.Judge(now, watching)

		fresh := now.Sub(watching) <= workloads.Silence
		working := now.Sub(reservation.ReportedAt) <= workloads.Silence &&
			now.Sub(reservation.ProgressedAt) < workloads.PrepareLimit

		if (fresh || working) && verdict != workloads.Keeps {
			run.Fatalf(
				"got %d for %+v at %s, watching since %s",
				verdict,
				reservation,
				now,
				watching,
			)
		}
	})
}

// The earlier limit ends the workload. A zero time sets no limit.
func TestExpired(t *testing.T) {
	t.Parallel()

	now := time.Unix(100, 0)
	before, after := now.Add(-time.Second), now.Add(time.Second)
	zero := time.Time{}

	for _, trial := range []struct {
		deadline, expiry time.Time
		reason           string
	}{
		{zero, zero, ""},
		{after, after, ""},
		{now, zero, workloads.DeadlineReason},
		{zero, now, workloads.ExpiredReason},
		{before, now, workloads.DeadlineReason},
		{now, before, workloads.ExpiredReason},
		{now, now, workloads.DeadlineReason},
	} {
		if got := workloads.Expired(now, trial.deadline, trial.expiry); got != trial.reason {
			t.Errorf(
				"deadline %v, expiry %v: got %q, want %q",
				trial.deadline,
				trial.expiry,
				got,
				trial.reason,
			)
		}
	}
}

// Safety: only a claimed instance whose worker has gone silent shows as unreachable.
func TestUnreachable(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	silent := now.Add(-workloads.UnreachableAfter - time.Second)

	var instance workloads.Instance

	for _, test := range []struct {
		state    workloads.InstanceState
		reported time.Time
		want     bool
	}{
		{workloads.InstanceClaimed, silent, true},
		{workloads.InstanceClaimed, now.Add(-workloads.UnreachableAfter), false},
		{workloads.InstanceClaimed, time.Time{}, false},
		{workloads.InstanceReserved, silent, false},
		{workloads.InstanceEnded, silent, false},
	} {
		instance.State, instance.WorkerReportedAt = test.state, test.reported
		if got := instance.Unreachable(now); got != test.want {
			t.Errorf("%s reported %s: %t", test.state, test.reported, got)
		}
	}
}

// Safety: a stored stop supersedes an end only if it came first or the end is undated.
func TestFolderEndPrecedesLateStop(t *testing.T) {
	t.Parallel()

	stoppedAt := time.Unix(200, 0)

	rapid.Check(t, func(run *rapid.T) {
		var folder workloads.Folder

		offset := rapid.IntRange(-10, 10).Draw(run, "finish offset")
		folder.Gone, folder.Marker = true, true
		folder.FinishedAt = stoppedAt.Add(time.Duration(offset))
		folder.Cause = &workloads.Cause{At: stoppedAt, Reason: workloads.StoppedReason, Grace: 0}

		if rapid.Bool().Draw(run, "exit code") {
			folder.ExitCode = new(3)
		}

		want, code := workloads.StoppedReason, (*int)(nil)
		if offset < 0 {
			want, code = workloads.LostReason, folder.ExitCode
			if code != nil {
				want = ""
			}
		}

		result, decided := folder.Result()
		if !decided || result.Reason != want || result.ExitCode != code ||
			!result.FinishedAt.Equal(folder.FinishedAt) {
			run.Fatalf("result %+v decided %t for %+v", result, decided, folder)
		}
	})
}

// instanceIn is an instance in this state, after the changes.
func instanceIn(
	state workloads.InstanceState,
	changes ...func(*workloads.Instance),
) workloads.Instance {
	var instance workloads.Instance

	instance.State = state
	for _, change := range changes {
		change(&instance)
	}

	return instance
}

const userStop = "user-request"

func hasStarted(instance *workloads.Instance) { instance.StartedAt = time.Unix(100, 0) }

func toldToStop(instance *workloads.Instance) {
	instance.StopRequestedAt, instance.StopReason = time.Unix(100, 0), userStop
}

func decided(outcome workloads.Outcome, reason string) func(*workloads.Instance) {
	return func(instance *workloads.Instance) {
		instance.Outcome, instance.Reason = outcome, reason
	}
}

type statusCase struct {
	instance workloads.Instance
	phase    workloads.InstancePhase
	why      string
}

func checkStatuses(t *testing.T, cases map[string]statusCase) {
	t.Helper()

	for name, test := range cases {
		if phase, why := test.instance.Status(); phase != test.phase || why != test.why {
			t.Errorf("%s: %s, %q", name, phase, why)
		}
	}
}

// Safety: an instance that hasn't ended never shows a final phase.
func TestOpenInstanceStatus(t *testing.T) {
	t.Parallel()

	const waiting = workloads.InstancePhaseWaiting

	bad := decided(workloads.OutcomeFailed, workloads.DeadlineReason)
	claimed := workloads.InstanceClaimed

	checkStatuses(t, map[string]statusCase{
		"held":      {instanceIn(workloads.InstanceHeld), waiting, ""},
		"waiting":   {instanceIn(workloads.InstanceWaiting), waiting, ""},
		"reserved":  {instanceIn(workloads.InstanceReserved), waiting, ""},
		"withdrawn": {instanceIn(workloads.InstanceWithdrawn), waiting, ""},
		"claimed":   {instanceIn(claimed), workloads.InstancePhaseProvisioning, ""},
		"started":   {instanceIn(claimed, hasStarted), workloads.InstancePhaseRunning, ""},
		"told to stop": {
			instanceIn(claimed, hasStarted, toldToStop), workloads.InstancePhaseStopping, userStop,
		},
		"command over": {
			instanceIn(claimed, hasStarted, bad), workloads.InstancePhaseStopping,
			workloads.DeadlineReason,
		},
	})
}

// Safety: only an instance that succeeded shows Succeeded.
func TestEndedInstanceStatus(t *testing.T) {
	t.Parallel()

	ended := func(changes ...func(*workloads.Instance)) workloads.Instance {
		return instanceIn(workloads.InstanceEnded, changes...)
	}
	stoppedByWorker := decided(workloads.OutcomeStopped, workloads.StoppedReason)

	checkStatuses(t, map[string]statusCase{
		"exit zero": {
			ended(decided(workloads.OutcomeSucceeded, "")), workloads.InstancePhaseSucceeded, "",
		},
		"past its deadline": {
			ended(decided(workloads.OutcomeFailed, workloads.DeadlineReason)),
			workloads.InstancePhaseFailed, workloads.DeadlineReason,
		},
		"stopped on request": {
			ended(toldToStop, stoppedByWorker), workloads.InstancePhaseFailed, userStop,
		},
		"stopped by its worker": {
			ended(stoppedByWorker), workloads.InstancePhaseFailed, workloads.StoppedReason,
		},
		"gone": {
			ended(toldToStop, decided(workloads.OutcomeLost, workloads.LostReason)),
			workloads.InstancePhaseLost, workloads.LostReason,
		},
	})
}

// Safety: only an instance that still has to boot, with an input that its folder
// doesn't have, waits for the worker to fetch it.
func TestFolderNeedsInput(t *testing.T) {
	t.Parallel()

	var needs workloads.Folder

	needs.Unbooted, needs.StdinContent = true, new(workloads.ContentRef)

	for name, test := range map[string]struct {
		change func(*workloads.Folder)
		want   bool
	}{
		"without it": {func(*workloads.Folder) {}, true},
		"booted":     {func(f *workloads.Folder) { f.Unbooted = false }, false},
		"none":       {func(f *workloads.Folder) { f.StdinContent = nil }, false},
		"there":      {func(f *workloads.Folder) { f.HasInput = true }, false},
		"ending":     {func(f *workloads.Folder) { f.Cause = new(workloads.Cause) }, false},
	} {
		folder := needs
		test.change(&folder)

		if got := folder.NeedsInput(); got != test.want {
			t.Errorf("%s: got %t", name, got)
		}
	}
}
