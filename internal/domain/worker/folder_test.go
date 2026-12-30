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
	case !folder.Held || folder.ExitCode != nil || folder.Cause != nil:
		return worker.Ending
	case !folder.StartedAt.IsZero():
		return worker.Running
	case folder.Marker:
		return worker.Starting
	default:
		return worker.Preparing
	}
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

// Safety: of a stop and an exit, the one that the host saw first stays.
func TestFolderCause(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		folder := drawFolder(run)
		stopped := time.Unix(rapid.Int64Range(150, 250).Draw(run, "stopped"), 0)
		folder.Cause = &worker.Cause{Reason: worker.StoppedReason, At: stopped, Grace: time.Second}

		result, decided := folder.Result()
		if decided != (folder.ExitCode != nil || folder.Gone) {
			run.Fatalf("decided: %t for %+v", decided, folder)
		}

		if folder.Entry().Phase != worker.Ending {
			run.Fatalf("phase of %+v", folder)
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
