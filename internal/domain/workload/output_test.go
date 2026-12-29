// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// A stream is complete or empty only when it's sealed, has its expected size and
// never missed anything. The test goes through every case with sizes up to 3, because
// random ones don't always include an empty stream.
func TestStreamState(t *testing.T) {
	t.Parallel()

	for size := range int64(4) {
		for _, missing := range []bool{false, true} {
			for _, sealed := range []bool{false, true} {
				output := workload.Output{
					Size: size, Expected: nil, Missing: missing, Sealed: sealed,
				}
				checkState(t, output)

				for expected := range int64(4) {
					output.Expected = &expected
					checkState(t, output)
				}
			}
		}
	}
}

func checkState(t *testing.T, output workload.Output) {
	t.Helper()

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
		t.Errorf("%+v: got %s, want %s", output, got, want)
	}
}

// The random streams above are seldom sealed and empty, so this one always is.
func TestEmptyStream(t *testing.T) {
	t.Parallel()

	output := workload.Output{Size: 0, Expected: new(int64(0)), Missing: false, Sealed: true}
	if got := output.State(); got != workload.StreamEmpty {
		t.Errorf("got %s", got)
	}
}
