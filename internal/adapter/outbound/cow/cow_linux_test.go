// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cow //nolint:testpackage // The test calls duplicate.

import (
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/support/files"
)

// The copy of a sparse disk has no data where the disk has a hole.
func TestDuplicateKeepsHoles(t *testing.T) {
	t.Parallel()

	from, _ := disk(t)

	//nolint:gosec // Inside the test directory.
	source, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = source.Close() }()

	dest := filepath.Join(filepath.Dir(from), "to")

	err = duplicate(t.Context(), source, dest)
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // Inside the test directory.
	target, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = target.Close() }()

	next, err := files.NextData(target, 0)
	if err != nil || next != 3<<20 {
		t.Errorf("the copy's data starts at %d: %v", next, err)
	}
}
