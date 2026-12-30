// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

func drawFolder(run *rapid.T) worker.Folder {
	var folder worker.Folder

	folder.StartID, folder.Reservation = "start", rapid.Uint64Range(1, 9).Draw(run, "reservation")
	folder.Held, folder.Marker = rapid.Bool().Draw(run, "held"), rapid.Bool().Draw(run, "marker")
	folder.Gone = !folder.Held && rapid.Bool().Draw(run, "gone")
	folder.Unclaimed = rapid.Bool().Draw(run, "unclaimed")
	folder.Claimed = !folder.Unclaimed && rapid.Bool().Draw(run, "claimed")
	folder.Unbooted = folder.Claimed && rapid.Bool().Draw(run, "unbooted")
	folder.Answer = rapid.SampledFrom([]string{"", worker.EndedAnswer}).Draw(run, "answer")

	if rapid.Bool().Draw(run, "ran") {
		folder.StartedAt = time.Unix(100, 0)
	}

	if rapid.Bool().Draw(run, "exited") {
		folder.ExitCode, folder.FinishedAt = new(3), time.Unix(200, 0)
	}

	return folder
}

// phaseOf is how far the start in a folder is.
func phaseOf(folder worker.Folder) worker.Phase {
	switch {
	case folder.Cause != nil:
		return worker.Ending
	case folder.Unclaimed || folder.Unbooted && folder.StartedAt.IsZero():
		return waitingPhase(folder)
	}

	if !folder.Held || folder.ExitCode != nil {
		return worker.Ending
	}

	return alivePhase(folder)
}

// alivePhase is how far a start is whose supervisor or launch runs.
func alivePhase(folder worker.Folder) worker.Phase {
	switch {
	case !folder.StartedAt.IsZero():
		return worker.Running
	case folder.Marker || folder.Claimed:
		return worker.Starting
	default:
		return worker.Preparing
	}
}

// waitingPhase is the phase of a start whose boot is still to come.
func waitingPhase(folder worker.Folder) worker.Phase {
	if folder.Unclaimed {
		return worker.Preparing
	}

	return worker.Starting
}

// decidedOf says whether how the start in a folder ran is decided.
func decidedOf(folder worker.Folder) bool {
	return folder.ExitCode != nil || folder.Gone && !folder.Waits()
}

// reasonOf is why the start in a folder has no exit code, if it has none.
func reasonOf(folder worker.Folder) string {
	switch {
	case folder.ExitCode != nil:
		return ""
	case folder.Marker:
		return worker.LostReason
	default:
		return worker.NotStartedReason
	}
}

// Safety: a start stays in the reports until the server has had its last word and
// its virtual machine is gone, and each entry names it with its start time.
func TestFolderEntry(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		folder := drawFolder(run)
		entry := folder.Entry()

		if folder.Listed() == (folder.Gone && folder.Answer != "") {
			run.Fatalf("listed: %t for %+v", folder.Listed(), folder)
		}

		want := phaseOf(folder)
		if entry.ID != folder.StartID || entry.Reservation != folder.Reservation ||
			entry.Phase != want || !entry.StartedAt.Equal(folder.StartedAt) {
			run.Fatalf("entry %+v of %+v", entry, folder)
		}
	})
}

// A result has an exit code or a reason, and nothing is decided while the virtual
// machine may still run a main process without a status.
func TestFolderResult(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		folder := drawFolder(run)

		result, decided := folder.Result()
		if decided != decidedOf(folder) {
			run.Fatalf("decided: %t for %+v", decided, folder)
		}

		if !decided {
			return
		}

		reason := reasonOf(folder)
		if result.Reason != reason || result.ExitCode != folder.ExitCode ||
			!result.StartedAt.Equal(folder.StartedAt) ||
			!result.FinishedAt.Equal(folder.FinishedAt) ||
			!result.Stdout.Missing || !result.Stderr.Missing {
			run.Fatalf("result %+v of %+v", result, folder)
		}
	})
}

// A stopped start is ending, whatever else holds.
func TestFolderStoppedPhase(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		folder := drawFolder(run)
		folder.Cause = &worker.Cause{Reason: worker.StoppedReason, At: time.Unix(1, 0), Grace: 0}

		if folder.Entry().Phase != worker.Ending {
			run.Fatalf("phase of %+v", folder)
		}
	})
}

// Safety: of a stop and an exit, the one that the host saw first stays.
func TestFolderCause(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		folder := drawFolder(run)
		stopped := time.Unix(rapid.Int64Range(150, 250).Draw(run, "stopped"), 0)
		folder.Cause = &worker.Cause{Reason: worker.StoppedReason, At: stopped, Grace: time.Second}

		result, decided := folder.Result()
		if decided != (folder.ExitCode != nil || folder.Gone && !folder.Waits()) {
			run.Fatalf("decided: %t for %+v", decided, folder)
		}

		if decided && !standsFirst(folder, result, stopped) {
			run.Fatalf("result %+v of %+v", result, folder)
		}
	})
}

// standsFirst says whether the result has the earlier of the stop and the exit.
func standsFirst(folder worker.Folder, result worker.Result, stopped time.Time) bool {
	if folder.ExitCode != nil && folder.FinishedAt.Before(stopped) {
		return result.Reason == "" && result.ExitCode == folder.ExitCode
	}

	return result.Reason == worker.StoppedReason && result.ExitCode == nil
}

// Safety: a start takes room from the intent to claim it until its virtual
// machine is proven gone and no boot is due.
func TestFolderRoom(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		folder := drawFolder(run)
		if rapid.Bool().Draw(run, "cause") {
			folder.Cause = &worker.Cause{
				Reason: worker.StoppedReason, At: time.Unix(1, 0), Grace: 0,
			}
		}

		waits := folder.Unclaimed || folder.Unbooted && folder.Cause == nil
		room := folder.Answer == "" && (!folder.Gone || waits)

		if folder.Waits() != waits || folder.TakesRoom() != room {
			run.Fatalf("waits %t, room %t for %+v", folder.Waits(), folder.TakesRoom(), folder)
		}
	})
}

// A supervisor that runs is starting from its marker on, and the marker tells a
// lost start from one that never ran.
func TestFolderMarker(t *testing.T) {
	t.Parallel()

	for marker, want := range map[bool]struct {
		phase  worker.Phase
		reason string
	}{
		true:  {worker.Starting, worker.LostReason},
		false: {worker.Preparing, worker.NotStartedReason},
	} {
		var running, ended worker.Folder

		running.Held, running.Marker = true, marker
		ended.Gone, ended.Marker = true, marker
		result, decided := ended.Result()

		if got := running.Entry().Phase; got != want.phase || !decided ||
			result.Reason != want.reason {
			t.Errorf("marker %t: %s, %+v", marker, got, result)
		}
	}
}

// A limit is over from its moment on, the earlier one counts, and no time is no
// limit.
func TestExpired(t *testing.T) {
	t.Parallel()

	moment := func(second int64) time.Time { return time.Unix(second, 0) }

	var never time.Time

	for _, test := range []struct {
		now               int64
		deadline, expires time.Time
		want              string
	}{
		{100, never, never, ""},
		{99, moment(100), moment(200), ""},
		{100, moment(100), moment(200), worker.DeadlineReason},
		{300, moment(100), moment(200), worker.DeadlineReason},
		{100, moment(200), moment(100), worker.ExpiredReason},
		{300, moment(200), moment(100), worker.ExpiredReason},
		{100, moment(100), moment(100), worker.DeadlineReason},
		{100, never, moment(100), worker.ExpiredReason},
		{100, moment(100), never, worker.DeadlineReason},
		{100, moment(101), never, ""},
	} {
		if got := worker.Expired(moment(test.now), test.deadline, test.expires); got != test.want {
			t.Errorf("%+v: %q", test, got)
		}
	}
}

// A claimed start is starting, and an end at its time to live has failed.
func TestClaimedPhaseAndExpiry(t *testing.T) {
	t.Parallel()

	var folder worker.Folder

	folder.Held, folder.Claimed = true, true

	var result worker.Result

	result.Reason = worker.ExpiredReason
	result.ExitCode = new(0)

	outcome, code := result.Verdict()
	if folder.Entry().Phase != worker.Starting || outcome != worker.Failed || code != nil {
		t.Errorf("%s, %s", folder.Entry().Phase, outcome)
	}
}

// Safety: a limit ends a start only while its machine may run or its boot is
// due, and never one that has an exit or a reason already.
func TestOverdue(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		folder := drawFolder(run)
		folder.Deadline = time.Unix(rapid.Int64Range(100, 300).Draw(run, "deadline"), 0)
		now := time.Unix(rapid.Int64Range(100, 300).Draw(run, "now"), 0)

		if rapid.Bool().Draw(run, "cause") {
			folder.Cause = &worker.Cause{Reason: worker.StoppedReason, At: now, Grace: 0}
		}

		if got, want := folder.Overdue(now), overdueOf(folder, now); got != want {
			run.Fatalf("overdue %q, want %q for %+v", got, want, folder)
		}
	})
}

func overdueOf(folder worker.Folder, now time.Time) string {
	over := folder.Cause != nil || folder.ExitCode != nil || folder.Answer != ""
	gone := !folder.Held && !folder.Unbooted

	if over || gone || now.Before(folder.Deadline) {
		return ""
	}

	return worker.DeadlineReason
}

// Every condition of Overdue has both outcomes.
func TestOverdueCases(t *testing.T) {
	t.Parallel()

	past := time.Unix(1, 0)

	for name, test := range map[string]struct {
		change func(*worker.Folder)
		want   string
	}{
		"running":  {func(f *worker.Folder) { f.Held = true }, worker.DeadlineReason},
		"due":      {func(f *worker.Folder) { f.Unbooted = true }, worker.DeadlineReason},
		"gone":     {func(*worker.Folder) {}, ""},
		"answered": {func(f *worker.Folder) { f.Held, f.Answer = true, "ended" }, ""},
		"exited":   {func(f *worker.Folder) { f.Held, f.ExitCode = true, new(0) }, ""},
		"stopped": {func(f *worker.Folder) {
			f.Held, f.Cause = true, &worker.Cause{Reason: "stopped", At: past, Grace: 0}
		}, ""},
	} {
		var folder worker.Folder

		folder.Deadline = past
		test.change(&folder)

		if got := folder.Overdue(time.Unix(2, 0)); got != test.want {
			t.Errorf("%s: %q", name, got)
		}
	}
}
