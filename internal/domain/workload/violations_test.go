// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// records gives a new counter a violation at each offset from one instant.
func records(offsets ...time.Duration) []bool {
	var counter workload.ViolationCounter

	start := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	got := make([]bool, len(offsets))

	for i, offset := range offsets {
		got[i] = counter.Record(start.Add(offset))
	}

	return got
}

func TestViolationCounter(t *testing.T) {
	t.Parallel()

	const (
		min1 = time.Minute
		end  = workload.ViolationWindow
	)

	for name, row := range map[string]struct {
		at   []time.Duration
		want []bool
	}{
		"the third":             {[]time.Duration{0, min1, 2 * min1}, []bool{false, false, true}},
		"end of the window":     {[]time.Duration{0, min1, end}, []bool{false, false, true}},
		"a nanosecond after it": {[]time.Duration{0, min1, end + 1}, []bool{false, false, false}},
		"equal times":           {[]time.Duration{0, 0, 0}, []bool{false, false, true}},
		"the window moves along": {
			[]time.Duration{0, min1, 2 * min1, 3 * min1, end + 2*min1 + 1},
			[]bool{false, false, true, true, false},
		},
		"a clock that goes back": {
			[]time.Duration{20 * min1, 5 * min1, 21 * min1, 30 * min1},
			[]bool{false, false, true, true},
		},
		"one after a quiet while": {[]time.Duration{0, 0, 0, end + 1}, []bool{false, false, true, false}},
	} {
		if got := records(row.at...); !slices.Equal(got, row.want) {
			t.Errorf("%s: got %v, want %v", name, got, row.want)
		}
	}
}

// Safety: Record is true exactly when the window holds ViolationLimit or more
// violations, whatever the clock does. This tries every sequence of five steps,
// and compares with a count over all of them.
func TestViolationCounterEverySequence(t *testing.T) {
	t.Parallel()

	const end = workload.ViolationWindow

	steps := []time.Duration{-time.Minute, 0, 1, end / 2, end, end + 1}
	sequences := 1

	for range 5 {
		sequences *= len(steps)
	}

	for number := range sequences {
		var (
			offsets, seen []time.Duration
			want          []bool
			offset        time.Duration
		)

		latest := -time.Hour // before any step

		for code := number; len(offsets) < 5; code /= len(steps) {
			offset += steps[code%len(steps)]
			latest = max(latest, offset)

			offsets, seen = append(offsets, offset), append(seen, latest)
			within := slices.DeleteFunc(slices.Clone(seen), func(old time.Duration) bool {
				return latest-old > end
			})
			want = append(want, len(within) >= workload.ViolationLimit)
		}

		if got := records(offsets...); !slices.Equal(got, want) {
			t.Fatalf("%v: got %v, want %v", offsets, got, want)
		}
	}
}
