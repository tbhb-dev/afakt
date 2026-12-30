// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

func TestJudge(t *testing.T) {
	t.Parallel()

	const tick = time.Nanosecond

	start := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	after := start.Add
	reported := func(last, progressed time.Time) worker.Reservation {
		return worker.Reservation{ReservedAt: start, ReportedAt: last, ProgressedAt: progressed}
	}

	var never time.Time

	for name, row := range map[string]struct {
		reservation   worker.Reservation
		now, watching time.Time
		want          worker.Verdict
	}{
		"silent just before": {reported(start, never), after(30 * time.Second), never, worker.Keeps},
		"silent just after": {
			reported(start, never), after(30*time.Second + tick), never, worker.Silent,
		},
		"unlisted just before": {
			reported(after(100*time.Second), never), after(2*time.Minute - tick), never, worker.Keeps,
		},
		"unlisted just after": {
			reported(after(100*time.Second), never), after(2 * time.Minute), never, worker.Unlisted,
		},
		"stalled just before": {
			reported(after(3*time.Minute), after(time.Minute)), after(3*time.Minute - tick), never,
			worker.Keeps,
		},
		"stalled just after": {
			reported(after(3*time.Minute), after(time.Minute)), after(3 * time.Minute), never, worker.Stalled,
		},
		"a download of ten minutes": {
			reported(after(10*time.Minute), after(9*time.Minute)), after(10 * time.Minute), never, worker.Keeps,
		},
		"a server that was down": {
			reported(start, start), after(time.Hour), after(time.Hour), worker.Keeps,
		},
		"still silent after the server is back": {
			reported(start, start), after(time.Hour + 31*time.Second), after(time.Hour), worker.Silent,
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
		reservation := worker.Reservation{
			ReservedAt: instant("reserved"), ReportedAt: instant("reported"),
			ProgressedAt: instant("progressed"),
		}
		now, watching := instant("now"), instant("watching")
		verdict := reservation.Judge(now, watching)

		fresh := now.Sub(watching) <= worker.Silence
		working := now.Sub(reservation.ReportedAt) <= worker.Silence &&
			now.Sub(reservation.ProgressedAt) < worker.PrepareLimit

		if (fresh || working) && verdict != worker.Keeps {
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
