// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package atomicfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// write leaves a closed file at path, because Windows can't move an open one.
func write(t *testing.T, path string) {
	t.Helper()

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestCreateReportsAFailure(t *testing.T) {
	t.Parallel()

	parent := filepath.Join(t.TempDir(), "file")
	write(t, parent)

	err := atomicfile.Create(filepath.Join(parent, "owner"))
	if err == nil {
		t.Error("made a lock inside a file")
	}
}

func TestPlaceKeepsAnExistingFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	from, dest := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	write(t, from)

	err := atomicfile.Place(from, dest)
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat(from)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old name is still there: %v", err)
	}

	write(t, from)

	err = atomicfile.Place(from, dest)
	if !errors.Is(err, os.ErrExist) {
		t.Errorf("place over a file: %v; want %v", err, os.ErrExist)
	}
}

func TestReplace(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	path := filepath.Join(folder, "file")

	for _, want := range []string{"old", "new"} {
		before, _ := os.Stat(path)      // At first, there's none.
		_ = os.SameFile(before, before) // On Windows, only this reads the file's ID.

		err := atomicfile.Replace(path, []byte(want))
		after, _ := os.Stat(path)
		got, readErr := os.ReadFile(path) //nolint:gosec // The test's own folder.

		// Whoever reads the old file must not see a part of the new data in it.
		written := os.SameFile(before, after)
		if errors.Join(err, readErr) != nil || string(got) != want || written {
			t.Fatalf("Replace: %q, into the old file: %t, %v, %v", got, written, err, readErr)
		}
	}

	taken := filepath.Join(folder, "taken")

	err := os.Mkdir(taken, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	// A file can't take the place of a folder, and there's no such folder as "no".
	for _, path := range []string{taken, filepath.Join(folder, "no", "file")} {
		if atomicfile.Replace(path, nil) == nil {
			t.Errorf("Replace wrote %s", path)
		}
	}

	left, err := filepath.Glob(filepath.Join(folder, ".new-*"))
	if err != nil || len(left) > 0 {
		t.Errorf("Replace left %v: %v", left, err)
	}
}
