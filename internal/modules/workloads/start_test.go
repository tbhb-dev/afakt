// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

func drawFolder(run *rapid.T) workloads.Folder {
	var folder workloads.Folder

	folder.StartID, folder.Reservation = "start", rapid.Int64Range(1, 9).Draw(run, "reservation")
	folder.Held, folder.Marker = rapid.Bool().Draw(run, "held"), rapid.Bool().Draw(run, "marker")
	folder.Gone = !folder.Held && rapid.Bool().Draw(run, "gone")
	folder.Answer = rapid.SampledFrom([]string{"", "ended"}).Draw(run, "answer")

	if rapid.Bool().Draw(run, "ran") {
		folder.StartedAt = time.Unix(100, 0)
	}

	if rapid.Bool().Draw(run, "exited") {
		folder.ExitCode, folder.FinishedAt = new(3), time.Unix(200, 0)
	}

	return folder
}

// phaseOf is how far the start in a folder is.
func phaseOf(folder workloads.Folder) workloads.Phase {
	switch {
	case !folder.Held || folder.ExitCode != nil:
		return workloads.PhaseEnding
	case !folder.StartedAt.IsZero():
		return workloads.PhaseRunning
	case folder.Marker:
		return workloads.PhaseStarting
	default:
		return workloads.PhasePreparing
	}
}

// reasonOf is why the start in a folder has no exit code, if it has none.
func reasonOf(folder workloads.Folder) string {
	switch {
	case folder.ExitCode != nil:
		return ""
	case folder.Marker:
		return workloads.LostReason
	default:
		return workloads.NotStartedReason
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
		if decided != (folder.ExitCode != nil || folder.Gone) {
			run.Fatalf("decided: %t for %+v", decided, folder)
		}

		if !decided {
			return
		}

		reason := reasonOf(folder)
		if result.Reason != reason || result.ExitCode != folder.ExitCode ||
			!result.StartedAt.Equal(folder.StartedAt) ||
			!result.FinishedAt.Equal(folder.FinishedAt) {
			run.Fatalf("result %+v of %+v", result, folder)
		}
	})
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

// Safety: only a claimed start whose worker has gone silent shows as unreachable.
func TestUnreachable(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	silent := now.Add(-workloads.UnreachableAfter - time.Second)

	var start workloads.Start

	for _, test := range []struct {
		state    workloads.StartState
		reported time.Time
		want     bool
	}{
		{workloads.StartClaimed, silent, true},
		{workloads.StartClaimed, now.Add(-workloads.UnreachableAfter), false},
		{workloads.StartClaimed, time.Time{}, false},
		{workloads.StartReserved, silent, false},
		{workloads.StartEnded, silent, false},
	} {
		start.State, start.WorkerReportedAt = test.state, test.reported
		if got := start.Unreachable(now); got != test.want {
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
