// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// A stream is complete or empty only when it's sealed, has its expected size and
// never missed anything.
func TestStreamState(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		size := rapid.Int64Range(0, 3)

		output := workload.Output{
			Size: size.Draw(run, "size"), Expected: nil,
			Missing: rapid.Bool().Draw(run, "missing"), Sealed: rapid.Bool().Draw(run, "sealed"),
		}
		if rapid.Bool().Draw(run, "known") {
			output.Expected = new(size.Draw(run, "expected"))
		}

		whole := output.Sealed && output.Expected != nil && *output.Expected == output.Size

		want := workload.StreamMissing

		switch {
		case output.Missing:
		case !output.Sealed:
			want = workload.StreamOpen
		case whole && output.Size == 0:
			want = workload.StreamEmpty
		case whole:
			want = workload.StreamComplete
		}

		if got := output.State(); got != want {
			run.Fatalf("%+v: got %s, want %s", output, got, want)
		}
	})
}

// The random streams above are seldom sealed and empty, so this one always is.
func TestEmptyStream(t *testing.T) {
	t.Parallel()

	output := workload.Output{Size: 0, Expected: new(int64(0)), Missing: false, Sealed: true}
	if got := output.State(); got != workload.StreamEmpty {
		t.Errorf("got %s", got)
	}
}
