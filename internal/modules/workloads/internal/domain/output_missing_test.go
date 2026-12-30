// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// A stream misses something if anyone said so, or if bytes didn't arrive.
func TestMissingOutput(t *testing.T) {
	t.Parallel()

	if !domain.MissingOutput(true, false, 3, 3) {
		t.Error("equal byte counts cleared the previous missing flag")
	}

	if !domain.MissingOutput(false, true, 3, 3) {
		t.Error("equal byte counts hid the reported missing flag")
	}

	rapid.Check(t, func(run *rapid.T) {
		previous, reported := rapid.Bool().Draw(run, "previous"), rapid.Bool().Draw(run, "reported")
		complete, expected := rapid.Int64Range(0, 3).Draw(run, "complete"),
			rapid.Int64Range(0, 3).Draw(run, "expected")

		want := previous || reported || expected > complete
		if domain.MissingOutput(previous, reported, complete, expected) != want {
			run.Fatalf("got %t", !want)
		}
	})
}
