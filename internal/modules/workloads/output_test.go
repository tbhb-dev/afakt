// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"testing"

	workloads "go.tbhb.dev/afakt/internal/modules/workloads"
)

// A stream is complete or empty only when it's sealed, has its expected size and
// never missed anything. The test goes through every case with sizes up to 3, because
// random ones don't always include an empty stream.
func TestStreamState(t *testing.T) {
	t.Parallel()

	for size := range int64(4) {
		for _, missing := range []bool{false, true} {
			for _, sealed := range []bool{false, true} {
				output := workloads.Output{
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

func checkState(t *testing.T, output workloads.Output) {
	t.Helper()

	whole := output.Sealed && output.Expected != nil && *output.Expected == output.Size
	want := workloads.StreamMissing

	switch {
	case output.Missing:
	case !output.Sealed:
		want = workloads.StreamOpen
	case whole && output.Size == 0:
		want = workloads.StreamEmpty
	case whole:
		want = workloads.StreamComplete
	}

	if got := output.State(); got != want {
		t.Errorf("%+v: got %s, want %s", output, got, want)
	}
}

// The random streams above are seldom sealed and empty, so this one always is.
func TestEmptyStream(t *testing.T) {
	t.Parallel()

	output := workloads.Output{Size: 0, Expected: new(int64(0)), Missing: false, Sealed: true}
	if got := output.State(); got != workloads.StreamEmpty {
		t.Errorf("got %s", got)
	}
}
