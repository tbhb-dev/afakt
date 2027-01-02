// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

func TestPlacePatch(t *testing.T) {
	t.Parallel()

	ref := &workloads.PatchRef{Size: 4, Digest: "d1"}
	check := func(size int64, digest string, standing domain.Standing, stored *workloads.PatchRef,
		wantDone bool, wantErr error,
	) {
		done, err := domain.PlacePatch(size, digest, standing, stored)
		if done != wantDone || !errors.Is(err, wantErr) {
			t.Errorf("PlacePatch(%d,%s,%v): got (%t,%v)", size, digest, standing, done, err)
		}
	}

	check(4, "d1", domain.Holds, nil, false, nil)
	check(4, "d1", domain.Holds, ref, true, nil)
	check(4, "d1", domain.Repeats, ref, true, nil)
	check(5, "d1", domain.Holds, ref, false, workloads.ErrPatchConflict)
	check(4, "d2", domain.Holds, ref, false, workloads.ErrPatchConflict)
	check(4, "d1", domain.Repeats, nil, false, workloads.ErrPatchRefused)
	check(4, "d1", domain.NotHeld, ref, false, workloads.ErrPatchRefused)
	// Before the bytes arrive, only the digest says which patch it is.
	check(domain.PatchSizeUnsent, "d1", domain.Holds, ref, true, nil)
	check(domain.PatchSizeUnsent, "d2", domain.Holds, ref, false, workloads.ErrPatchConflict)
}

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
