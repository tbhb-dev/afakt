// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"go.tbhb.dev/afakt/internal/support/files"
)

const child = "AFAKT_TEST_CHILD"

// write leaves a closed file at path, because Windows can't move an open one.
func write(t *testing.T, path string) {
	t.Helper()

	err := os.WriteFile(path, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

// With the variable set, the test binary only waits for its input to close, so
// that a test can hand it a lock.
func TestMain(m *testing.M) {
	if os.Getenv(child) == "1" {
		_, _ = os.Stdout.WriteString("up")
		_, _ = io.Copy(io.Discard, os.Stdin)

		os.Exit(0)
	}

	os.Exit(m.Run())
}

func TestLock(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "owner")

	expect(t, path, files.Shared, os.ErrNotExist)

	create(t, path)
	create(t, path) // Creating twice is fine.

	first := expect(t, path, files.Shared, nil)
	second := expect(t, path, files.Shared, nil)
	expect(t, path, files.Exclusive, files.ErrLocked)
	create(t, path)

	err := unlock(first, second)
	if err != nil {
		t.Fatal(err)
	}

	sole := expect(t, path, files.Exclusive, nil)
	expect(t, path, files.Shared, files.ErrLocked)
	create(t, path)

	waited := make(chan error, 1)

	go func() {
		lock, err := files.WaitLock(path, files.Exclusive)
		if err == nil {
			err = lock.Unlock()
		}

		waited <- err
	}()

	err = errors.Join(unlock(sole), <-waited)
	if err != nil {
		t.Fatal(err)
	}

	// Removing a locked file works, so a workload folder can be removed.
	last := expect(t, path, files.Exclusive, nil)

	err = errors.Join(os.Remove(path), unlock(last))
	if err != nil {
		t.Error(err)
	}
}

func create(t *testing.T, path string) {
	t.Helper()

	err := files.Create(path)
	if err != nil {
		t.Fatal(err)
	}
}

func expect(t *testing.T, path string, mode files.Mode, want error) *files.Lock {
	t.Helper()

	lock, err := files.TryLock(path, mode)
	if !errors.Is(err, want) {
		t.Fatalf("lock with mode %d: %v; want %v", mode, err, want)
	}

	return lock
}

// unlock tolerates nil locks, because the nil analyzer doesn't know that
// [testing.T.Fatal] stops a test.
func unlock(locks ...*files.Lock) error {
	var err error

	for _, lock := range locks {
		if lock != nil {
			err = errors.Join(err, lock.Unlock())
		}
	}

	return err
}

// A lock keeps describing its file after another one has taken its path.
func TestLockStat(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "owner")
	create(t, path)

	lock := expect(t, path, files.Shared, nil)
	if lock == nil {
		return // Unreachable after expect.
	}

	err := os.Rename(path, path+".old")
	create(t, path)

	locked, statErr := lock.Stat()
	old, oldErr := os.Stat(path + ".old")
	current, currentErr := os.Stat(path)

	err = errors.Join(err, statErr, oldErr, currentErr, unlock(lock))
	if err != nil || !os.SameFile(locked, old) || os.SameFile(locked, current) {
		t.Errorf("the lock describes %v: %v", locked, err)
	}
}

func TestCreateReportsAFailure(t *testing.T) {
	t.Parallel()

	parent := filepath.Join(t.TempDir(), "file")
	write(t, parent)

	err := files.Create(filepath.Join(parent, "owner"))
	if err == nil {
		t.Error("made a lock inside a file")
	}
}

// The child keeps the lock after the parent has closed its copy.
func TestLockSharedWithChild(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "owner")

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	create(t, path)

	lock := expect(t, path, files.Exclusive, nil)
	if lock == nil {
		return // Unreachable after expect.
	}

	//nolint:gosec // This test's own program.
	command := exec.CommandContext(t.Context(), self)
	command.Env = []string{child + "=1"}
	lock.ShareWith(command)

	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = command.Start()
	if err != nil {
		t.Fatal(err)
	}

	_, err = io.ReadFull(stdout, make([]byte, len("up")))

	err = errors.Join(err, lock.Close())
	if err != nil {
		t.Fatal(err)
	}

	expect(t, path, files.Shared, files.ErrLocked)

	err = errors.Join(stdin.Close(), command.Wait())
	if err != nil {
		t.Fatal(err)
	}

	after, err := files.WaitLock(path, files.Exclusive)
	if err != nil {
		t.Fatal(err)
	}

	err = unlock(after)
	if err != nil {
		t.Error(err)
	}
}

func TestPlaceKeepsAnExistingFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	from, dest := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	write(t, from)

	err := files.Place(from, dest)
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat(from)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old name is still there: %v", err)
	}

	write(t, from)

	err = files.Place(from, dest)
	if !errors.Is(err, os.ErrExist) {
		t.Errorf("place over a file: %v; want %v", err, os.ErrExist)
	}
}

func TestNextData(t *testing.T) {
	t.Parallel()

	const (
		data = 3 << 20
		size = 8 << 20
	)

	file, err := os.Create(filepath.Join(t.TempDir(), "disk"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	noData(t, file, 0) // An empty file.

	_, err = file.WriteAt([]byte("data"), data)

	err = errors.Join(err, file.Truncate(size))
	if err != nil {
		t.Fatal(err)
	}

	// A file system without holes reports all of the file as data.
	next, err := files.NextData(file, 0)
	if err != nil || next < 0 || next > data {
		t.Errorf("data from 0 is at %d: %v", next, err)
	}

	next, err = files.NextData(file, data+1)
	if err != nil || next != data+1 {
		t.Errorf("data from inside it is at %d: %v", next, err)
	}

	noData(t, file, size)
	noData(t, file, size+1)
}

func noData(t *testing.T, file *os.File, offset int64) {
	t.Helper()

	next, err := files.NextData(file, offset)
	if !errors.Is(err, io.EOF) {
		t.Errorf("data from %d is at %d: %v; want %v", offset, next, err, io.EOF)
	}
}

// Only the file system's own description says what's allocated.
func TestUsedWithoutADescription(t *testing.T) {
	t.Parallel()

	described, err := fs.Stat(fstest.MapFS{}, ".")
	if err != nil || files.Used(described) != 0 {
		t.Error("expected no use for an entry without a description", err)
	}
}

func TestLimit(t *testing.T) {
	t.Parallel()

	var kept strings.Builder

	writer := files.Limit(&kept, 5)

	for _, text := range []string{"abc", "def", "ghi"} {
		n, err := io.WriteString(writer, text)
		if n != len(text) || err != nil {
			t.Errorf("wrote %d of %q: %v", n, text, err)
		}
	}

	if kept.String() != "abcde" {
		t.Errorf("kept %q", kept.String())
	}
}

func TestReplace(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	path := filepath.Join(folder, "file")

	for _, want := range []string{"old", "new"} {
		err := files.Replace(path, []byte(want))
		got, readErr := os.ReadFile(path) //nolint:gosec // The test's own folder.

		if err != nil || readErr != nil || string(got) != want {
			t.Fatalf("Replace: %q, %v, %v", got, err, readErr)
		}
	}

	taken := filepath.Join(folder, "taken")

	err := os.Mkdir(taken, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	// A file can't take the place of a folder, and there's no such folder as "no".
	for _, path := range []string{taken, filepath.Join(folder, "no", "file")} {
		if files.Replace(path, nil) == nil {
			t.Errorf("Replace wrote %s", path)
		}
	}

	left, err := filepath.Glob(filepath.Join(folder, ".new-*"))
	if err != nil || len(left) > 0 {
		t.Errorf("Replace left %v: %v", left, err)
	}
}
