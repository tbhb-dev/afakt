// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"math"
	"slices"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

func TestParseBytes(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		unit := int64(1)
		for _, suffix := range []string{"B", "KiB", "MiB", "GiB", "TiB"} {
			maximum := math.MaxInt64 / unit
			draw := rapid.Int64().Draw(run, suffix)

			for _, n := range []int64{-1, 0, maximum, maximum + 1, draw} {
				value := strconv.FormatInt(n, 10) + suffix
				got, err := worker.ParseBytes(value)

				if (err == nil) != (n >= 0 && n <= maximum) || err == nil && got != n*unit {
					run.Fatalf("%s gave %d, %v", value, got, err)
				}
			}

			unit *= 1024
		}
	})
}

// Safety: a size keeps its number of bytes on the wire.
func TestFormatBytes(t *testing.T) {
	t.Parallel()

	for count, want := range map[int64]string{
		0: "0B", 1023: "1023B", 1024: "1KiB", 512 << 20: "512MiB", 8 << 30: "8GiB",
		1 << 50: "1024TiB", math.MaxInt64: "9223372036854775807B",
	} {
		if got := worker.FormatBytes(count); got != want {
			t.Errorf("%d: got %s, want %s", count, got, want)
		}
	}

	rapid.Check(t, func(run *rapid.T) {
		shift := rapid.IntRange(0, 50).Draw(run, "shift")
		count := rapid.Int64Range(0, math.MaxInt64>>shift).Draw(run, "count") << shift
		text := worker.FormatBytes(count)

		got, err := worker.ParseBytes(text)
		if err != nil || got != count || len(text) > 24 {
			run.Fatalf("%d became %s, then %d, %v", count, text, got, err)
		}
	})
}

func FuzzParseBytes(f *testing.F) {
	f.Fuzz(func(t *testing.T, value string) {
		n, err := worker.ParseBytes(value)
		if err == nil && n < 0 {
			t.Fatal(n)
		}
	})
}

func TestNewer(t *testing.T) {
	t.Parallel()

	type pair [2]int64

	newer := func(a, b pair) bool { return worker.Newer(a[0], a[1], b[0], b[1]) }

	rapid.Check(t, func(run *rapid.T) {
		draw := func() pair {
			return pair{rapid.Int64().Draw(run, "run"), rapid.Int64().Draw(run, "sequence")}
		}
		first, second, third := draw(), draw(), draw()

		for _, other := range []pair{
			first, second,
			{first[0], math.MinInt64},
			{first[0], math.MaxInt64},
			{math.MinInt64, math.MaxInt64},
			{math.MaxInt64, math.MinInt64},
		} {
			order := slices.Compare(first[:], other[:])
			if newer(first, other) != (order > 0) || newer(other, first) != (order < 0) {
				run.Fatalf("wrong order for %v and %v", first, other)
			}
		}

		if newer(first, second) && newer(second, third) && !newer(first, third) {
			run.Fatalf("not transitive for %v, %v, %v", first, second, third)
		}
	})
}
