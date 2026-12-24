// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package watchdog_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/watchdog"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/domain/watchdog:watchdog_test --test_arg=-rapid.seed=SEED

// longestGap is the longest time between two checks that count as in a row.
const longestGap = 45 * time.Second

// check is one check of the server, and what came before it.
type check struct {
	seen watchdog.State
	gap  time.Duration
}

// GoString is how rapid prints a check of a failed case.
func (c check) GoString() string { return string(c.seen) + " after " + c.gap.String() }

// states draws what a check can see, and half the time a miss. Only the record
// can say that a server hangs.
func states() *rapid.Generator[watchdog.State] {
	return rapid.SampledFrom([]watchdog.State{
		watchdog.Silent,
		watchdog.Silent,
		watchdog.Silent,
		watchdog.Answers,
		watchdog.Paused,
		watchdog.Down,
	})
}

// gaps draws a time between two checks that count as in a row.
func gaps() *rapid.Generator[time.Duration] {
	return rapid.OneOf(
		rapid.SampledFrom([]time.Duration{20 * time.Second, longestGap, 0}),
		rapid.Map(
			rapid.Int64Range(0, int64(longestGap)),
			func(n int64) time.Duration { return time.Duration(n) },
		),
	)
}

// history draws up to 20 checks, from the first one on. Some come after the
// computer slept, or after its clock was set back.
func history() *rapid.Generator[[]check] {
	anyGap := rapid.OneOf(
		gaps(),
		rapid.SampledFrom([]time.Duration{longestGap + 1, time.Hour, -1, -time.Hour}),
	)

	return rapid.SliceOfN(rapid.Custom(func(run *rapid.T) check {
		return check{seen: states().Draw(run, "seen"), gap: anyGap.Draw(run, "gap")}
	}), 0, 20)
}

// start is the time before the first check.
func start() time.Time { return time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC) }

// threeMisses says whether the last three checks were misses in a row.
func threeMisses(checks []check) bool {
	if len(checks) < 3 {
		return false
	}

	for _, near := range checks[len(checks)-2:] {
		if near.seen != watchdog.Silent || near.gap < 0 || near.gap > longestGap {
			return false
		}
	}

	return checks[len(checks)-3].seen == watchdog.Silent
}

// A server hangs only if this check and the two before it got no answer from a
// process that runs, and the computer neither slept between them nor had its
// clock set back. A restart for any other reason would end jobs that still run.
func TestHangsOnlyAfterThreeMisses(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var record watchdog.Record

		now, checks := start(), history().Draw(run, "checks")

		for index, last := range checks {
			now = now.Add(last.gap)

			record = record.Next(last.seen, now)
			if record.State == watchdog.Hangs && !threeMisses(checks[:index+1]) {
				run.Fatalf("check %d hangs without three misses in a row", index)
			}
		}
	})
}

// Whatever happened before, a server that stops answering hangs at the third miss
// in a row, and at every later one. The two misses before that are only silent.
func TestHangsAtThirdMiss(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var record watchdog.Record

		now := start()
		for _, last := range history().Draw(run, "before") {
			now = now.Add(last.gap)
			record = record.Next(last.seen, now)
		}

		// This check isn't a miss, so the count starts after it.
		record = record.Next(rapid.SampledFrom([]watchdog.State{
			watchdog.Answers, watchdog.Paused, watchdog.Down,
		}).Draw(run, "last"), now)

		for index, gap := range rapid.SliceOfN(gaps(), 1, 6).Draw(run, "misses") {
			now = now.Add(gap)
			record = record.Next(watchdog.Silent, now)

			want := watchdog.Silent
			if index >= 2 {
				want = watchdog.Hangs
			}

			if record.State != want {
				run.Fatalf("miss %d in a row leaves %q, and not %q", index+1, record.State, want)
			}
		}
	})
}

// A server that answers, is paused or is down is just that, however long it was
// silent before, and the count of its misses starts again.
func TestOnlySilenceIsAMiss(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var record watchdog.Record

		now := start()
		for index, last := range history().Draw(run, "checks") {
			now = now.Add(last.gap)

			record = record.Next(last.seen, now)
			if last.seen != watchdog.Silent && (record.State != last.seen || record.Misses != 0) {
				run.Fatalf(
					"check %d saw %q and left %q with %d misses",
					index,
					last.seen,
					record.State,
					record.Misses,
				)
			}
		}
	})
}

// The record always has the time of this check, and the time of the last one that
// got an answer, or none if there was no answer yet.
func TestRecordHasTimes(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var (
			record   watchdog.Record
			answered time.Time
		)

		now := start()
		for index, last := range history().Draw(run, "checks") {
			now = now.Add(last.gap)
			if last.seen == watchdog.Answers {
				answered = now
			}

			record = record.Next(last.seen, now)
			if !record.CheckedAt.Equal(now) || !record.AnsweredAt.Equal(answered) {
				run.Fatalf(
					"check %d at %v, last answer at %v, left %+v",
					index,
					now,
					answered,
					record,
				)
			}
		}
	})
}
