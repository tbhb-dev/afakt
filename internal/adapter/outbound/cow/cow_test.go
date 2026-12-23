// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cow //nolint:testpackage // The tests call duplicate.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const size = 8 << 20

func disk(t *testing.T) (string, []byte) {
	t.Helper()

	want := make([]byte, size)
	copy(want[3<<20:], "first")
	copy(want[size-5:], "last!")

	path := filepath.Join(t.TempDir(), "from")

	//nolint:gosec // Inside the test directory.
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	_, first := file.WriteAt([]byte("first"), 3<<20)
	_, last := file.WriteAt([]byte("last!"), size-5)

	err = errors.Join(first, last)
	if err != nil {
		t.Fatal(err)
	}

	return path, want
}

func same(t *testing.T, path string, want []byte) {
	t.Helper()

	//nolint:gosec // Inside the test directory.
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, want) {
		t.Error("the content changed")
	}
}

func TestClone(t *testing.T) {
	t.Parallel()

	from, want := disk(t)
	dest := filepath.Join(filepath.Dir(from), "to")

	err := Clone(t.Context(), from, dest)
	if err != nil {
		t.Fatal(err)
	}

	same(t, dest, want)

	err = Clone(t.Context(), from, dest)
	if !errors.Is(err, os.ErrExist) {
		t.Errorf("second clone to one path: %v; want %v", err, os.ErrExist)
	}

	same(t, dest, want)
}

func TestDuplicate(t *testing.T) {
	t.Parallel()

	from, want := disk(t)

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

	same(t, dest, want)

	ended, cancel := context.WithCancel(t.Context())
	cancel()

	err = duplicate(ended, source, dest+"-ended")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("canceled copy: %v; want %v", err, context.Canceled)
	}

	_, err = os.Stat(dest + "-ended")
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a canceled copy left a file: %v", err)
	}
}
