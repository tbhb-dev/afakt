// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package atomicfile_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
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

var errFull = errors.New("the disk is full")

// A step that fails leaves the old file, except for the folder's sync, which comes
// after the rename. Record leaves no file after any of them.
func TestFailedStep(t *testing.T) {
	t.Parallel()

	for _, step := range []atomicfile.Step{
		atomicfile.Write, atomicfile.Sync, atomicfile.Rename, atomicfile.SyncFolder,
	} {
		t.Run(string(step), func(t *testing.T) {
			t.Parallel()
			checkFailedStep(t, step)
		})
	}
}

func checkFailedStep(t *testing.T, step atomicfile.Step) {
	t.Helper()

	folder := t.TempDir()
	replaced, recorded := filepath.Join(folder, "old"), filepath.Join(folder, "new")

	err := atomicfile.Replace(replaced, []byte("old"))
	if err != nil {
		t.Fatal(err)
	}

	var writer atomicfile.Writer

	writer.Fail = func(at atomicfile.Step, _ string) error {
		if at == step {
			return errFull
		}

		return nil
	}

	replaceErr := writer.Replace(replaced, []byte("new"))
	recordErr := writer.Record(recorded, []byte("new"))
	got, err := atomicfile.Read(replaced)
	left, globErr := filepath.Glob(filepath.Join(folder, "*"))

	want := "old"
	if step == atomicfile.SyncFolder {
		want = "new"
	}

	failed := errors.Is(replaceErr, errFull) && errors.Is(recordErr, errFull)
	if !failed || string(got) != want || len(left) != 1 || errors.Join(err, globErr) != nil {
		t.Errorf("replace: %v, record: %v, old: %q, left: %v, %v",
			replaceErr, recordErr, got, left, errors.Join(err, globErr))
	}
}

func TestRecord(t *testing.T) {
	t.Parallel()

	var writer atomicfile.Writer

	path := filepath.Join(t.TempDir(), "file")
	err := writer.Record(path, []byte("once"))
	got, readErr := atomicfile.Read(path)

	if errors.Join(err, readErr) != nil || string(got) != "once" {
		t.Errorf("record: %q, %v", got, errors.Join(err, readErr))
	}
}

// Two commands that fetch the same image replace the same record. On Windows, an
// ordinary rename or an ordinary read lets some of these fail.
func TestReplaceTogether(t *testing.T) {
	t.Parallel()

	const writers, readers = 8, 2

	path := filepath.Join(t.TempDir(), "file")

	err := atomicfile.Replace(path, []byte(sharedContent))
	if err != nil {
		t.Fatal(err)
	}

	var group sync.WaitGroup

	for range writers {
		group.Go(func() { replaceOften(t, path) })
	}

	for range readers {
		group.Go(func() { readOften(t, path) })
	}

	group.Wait()
}

const (
	sharedContent = "0123456789"
	sharedRounds  = 20
)

func replaceOften(t *testing.T, path string) {
	t.Helper()

	for range sharedRounds {
		err := atomicfile.Replace(path, []byte(sharedContent))
		if err != nil {
			t.Error(err)
		}
	}
}

func readOften(t *testing.T, path string) {
	t.Helper()

	for range sharedRounds {
		got, err := atomicfile.Read(path)
		if err != nil || string(got) != sharedContent {
			t.Errorf("read %q: %v", got, err)
		}
	}
}

// A placed file stays only if its folder syncs.
func TestKeep(t *testing.T) {
	t.Parallel()

	var writer, broken atomicfile.Writer

	broken.Fail = func(atomicfile.Step, string) error { return fs.ErrInvalid }
	path := filepath.Join(t.TempDir(), "file")
	err := errors.Join(writer.Record(path, []byte("once")), writer.Keep(path))

	_, kept := os.Stat(path)
	failed := broken.Keep(path)
	_, gone := os.Stat(path)

	if errors.Join(err, kept) != nil || failed == nil || !errors.Is(gone, fs.ErrNotExist) {
		t.Errorf("keep: %v, then %v and %v", errors.Join(err, kept), failed, gone)
	}
}
