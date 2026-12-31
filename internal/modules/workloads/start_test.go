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
			!result.FinishedAt.Equal(folder.FinishedAt) ||
			!result.Stdout.Missing || !result.Stderr.Missing {
			run.Fatalf("result %+v of %+v", result, folder)
		}
	})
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

// A held start is preparing, then starting at its marker, running once its start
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

// A start whose virtual machine is gone stays listed until the server has had its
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
		Reserved: []workloads.Offer{{StartID: "s", Reservation: 1, Number: 2}},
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
