// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cow //nolint:testpackage // The tests call duplicate.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/support/cow:cow_test --test_arg=-rapid.seed=SEED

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

func firstData(t *testing.T, path string) int64 {
	t.Helper()

	//nolint:gosec // Inside the test directory.
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	next, err := files.NextData(file, 0)
	if err != nil {
		t.Fatal(err)
	}

	return next
}

// Wherever a disk has its data, both ways to copy it keep every byte.
func TestCopiesKeepBytes(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	rapid.Check(t, func(run *rapid.T) {
		want := make([]byte, rapid.IntRange(0, 3*block).Draw(run, "size"))

		//nolint:gosec // Inside the test directory.
		source, err := os.Create(filepath.Join(folder, "from"))
		if err != nil {
			run.Fatal(err)
		}

		defer func() { _ = source.Close() }()

		err = source.Truncate(int64(len(want)))

		for range rapid.IntRange(0, 4).Draw(run, "writes") {
			start := rapid.IntRange(0, len(want)).Draw(run, "start")
			part := want[start:min(len(want), start+rapid.IntRange(0, block/8).Draw(run, "length"))]
			copy(part, bytes.Repeat([]byte{1}, len(part)))

			_, writeErr := source.WriteAt(part, int64(start))
			err = errors.Join(err, writeErr)
		}

		if err != nil {
			run.Fatal(err)
		}

		for name, copyDisk := range map[string]func(context.Context, *os.File, string) error{
			"clone": CloneFile, "copy": duplicate,
		} {
			dest := filepath.Join(folder, name)
			err := copyDisk(t.Context(), source, dest)
			got, readErr := os.ReadFile(dest) //nolint:gosec // Inside the test directory.

			err = errors.Join(err, readErr, os.Remove(dest))
			if err != nil || !bytes.Equal(got, want) {
				run.Fatalf("the %s differs from its source: %v", name, err)
			}
		}
	})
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

	// A file system without holes reports all of both files as data.
	first, second := firstData(t, from), firstData(t, dest)
	if second < first {
		t.Errorf("the copy's data starts at %d, before the source's at %d", second, first)
	}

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

// A copy whose last bytes may not be on the disk doesn't stay.
func TestCloneCloseFailureRemovesTarget(t *testing.T) {
	t.Parallel()

	target, err := os.Create(filepath.Join(t.TempDir(), "to"))
	if err != nil {
		t.Fatal(err)
	}

	err = target.Close()
	if err != nil {
		t.Fatal(err)
	}

	err = finish(target, nil)
	if !errors.Is(err, os.ErrClosed) {
		t.Errorf("a copy that can't close: %v; want %v", err, os.ErrClosed)
	}

	_, err = os.Stat(target.Name())
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the copy stayed: %v", err)
	}
}

// Blank reads on after a block of zeros.
func TestBlankReadsEveryBlock(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "disk")

	err := os.WriteFile(path, append(make([]byte, 2*block), 1), private)
	if err != nil {
		t.Fatal(err)
	}

	file, err := os.Open(path) //nolint:gosec // Inside the test directory.
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	empty, err := Blank(file)
	if err != nil || empty {
		t.Errorf("a disk whose last byte is data: %t and %v", empty, err)
	}
}

// Blank reads no hole. A workload's scratch disk has 64 GiB by default, and may
// have 1 TiB, nearly all of it holes, and a boot waits for Blank.
func TestBlankSkipsHoles(t *testing.T) {
	t.Parallel()

	const length, limit = 1 << 40, 20 * time.Second

	file, err := os.Create(filepath.Join(t.TempDir(), "disk"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	marked := files.MarkSparse(file)
	_, written := file.WriteAt(make([]byte, 1), 0) // Data that holds only zeros.

	err = errors.Join(marked, written, file.Truncate(length))
	if err != nil {
		t.Fatal(err)
	}

	blank := func(want bool) {
		t.Helper()

		type answer struct {
			empty bool
			err   error
		}

		answers := make(chan answer, 1)

		go func() {
			empty, err := Blank(file)
			answers <- answer{empty, err}
		}()

		select {
		case got := <-answers:
			if got.err != nil || got.empty != want {
				t.Fatalf("Blank: %t and %v; want %t", got.empty, got.err, want)
			}
		case <-time.After(limit):
			t.Fatalf("no answer from Blank in %s: it reads the holes", limit)
		}
	}

	blank(true)

	// Data beyond a hole still counts.
	_, err = file.WriteAt([]byte{1}, length-1)
	if err != nil {
		t.Fatal(err)
	}

	blank(false)
}

// Blank finds one byte wherever it lies, and wherever file stands.
func TestBlank(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	rapid.Check(t, func(run *rapid.T) {
		//nolint:gosec // Inside the test directory.
		file, err := os.Create(filepath.Join(folder, "disk"))
		if err != nil {
			run.Fatal(err)
		}

		defer func() { _ = file.Close() }()

		length := rapid.Int64Range(1, 3*block).Draw(run, "length")
		zeros := rapid.Int64Range(0, length-1).Draw(run, "zeros")
		_, writeErr := file.WriteAt(make([]byte, min(length-zeros, block/8)), zeros)
		err = errors.Join(file.Truncate(length), writeErr)

		_, seekErr := file.Seek(rapid.Int64Range(0, length).Draw(run, "from"), io.SeekStart)
		empty, blankErr := Blank(file)

		err = errors.Join(err, seekErr, blankErr)
		if err != nil || !empty {
			run.Fatalf("a disk of zeros: %t and %v", empty, err)
		}

		position := rapid.Int64Range(0, length-1).Draw(run, "position")
		_, err = file.WriteAt([]byte{1}, position)

		_, seekErr = file.Seek(length, io.SeekStart)
		empty, blankErr = Blank(file)

		err = errors.Join(err, seekErr, blankErr)
		if err != nil || empty {
			run.Fatalf("a disk with data at %d: %t and %v", position, empty, err)
		}
	})
}
