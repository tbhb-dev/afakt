// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"math"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

func TestParseBytes(t *testing.T) {
	t.Parallel()

	_, invalid := worker.ParseBytes("1.5GiB")
	if invalid == nil {
		t.Fatal("accepted a fraction")
	}

	rapid.Check(t, func(run *rapid.T) {
		unit := int64(1)
		for _, suffix := range []string{"B", "KiB", "MiB", "GiB", "TiB"} {
			maximum := math.MaxInt64 / unit
			draw := rapid.Int64Range(0, math.MaxInt64).Draw(run, suffix)

			for _, n := range []int64{maximum, maximum + 1, draw} {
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

func FuzzParseBytes(f *testing.F) {
	f.Fuzz(func(t *testing.T, value string) {
		n, err := worker.ParseBytes(value)
		if err == nil && n < 0 {
			t.Fatal(n)
		}
	})
}
