// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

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
		lock, err := host.New().WaitLock(t.Context(), path, files.Exclusive)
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

//nolint:ireturn // As the driver.
func expect(t *testing.T, path string, mode files.Mode, want error) files.Lock {
	t.Helper()

	lock, err := host.New().TryLock(path, mode)
	if !errors.Is(err, want) {
		t.Fatalf("lock with mode %d: %v; want %v", mode, err, want)
	}

	return lock
}

// unlock tolerates nil locks, because the nil analyzer doesn't know that
// [testing.T.Fatal] stops a test.
func unlock(locks ...files.Lock) error {
	var err error

	for _, lock := range locks {
		if lock != nil {
			err = errors.Join(err, lock.Unlock())
		}
	}

	return err
}

// Whatever happens before, a lock is given exactly when no other one excludes it.
func TestLocksExclude(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "owner")
	create(t, path)

	rapid.Check(t, func(run *rapid.T) {
		var held []files.Lock

		sole := false // An exclusive lock is held.

		defer func() { _ = unlock(held...) }()

		for range rapid.IntRange(1, 20).Draw(run, "steps") {
			mode := rapid.SampledFrom([]files.Mode{files.Shared, files.Exclusive}).Draw(run, "mode")
			free := len(held) == 0 || mode == files.Shared && !sole

			lock, err := host.New().TryLock(path, mode)

			switch {
			case free && err == nil:
				held, sole = append(held, lock), mode == files.Exclusive
			case !free && errors.Is(err, files.ErrLocked):
				last := len(held) - 1
				_ = held[last].Unlock() // The next steps show a failure.
				held = held[:last]
			default:
				_ = unlock(lock)

				run.Fatalf("lock with mode %d, free %t: %v", mode, free, err)
			}
		}
	})
}

// A wait ends with its context and leaves no lock behind. Otherwise, it has the lock
// at most one poll after the holder let go.
func TestWaitLock(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "owner")
	create(t, path)

	synctest.Test(t, func(t *testing.T) {
		wait := func() (files.Lock, time.Duration, error) {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			start := time.Now()
			lock, err := host.New().WaitLock(ctx, path, files.Exclusive)

			return lock, time.Since(start), err
		}

		holder := expect(t, path, files.Shared, nil)

		lock, took, err := wait()
		if lock != nil || !errors.Is(err, context.DeadlineExceeded) || took != time.Second {
			t.Errorf("a wait of a second ended after %s: %v", took, err)
		}

		const free = time.Second / 2

		time.AfterFunc(free, func() { _ = unlock(holder) })

		lock, took, err = wait()
		if err != nil || took < free || took > free+20*time.Millisecond {
			t.Errorf("a lock that was free after %s came after %s: %v", free, took, err)
		}

		_ = unlock(lock)
	})
}

func TestReplace(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	path := filepath.Join(folder, "file")

	for _, want := range []string{"old", "new"} {
		before, _ := os.Stat(path)      // At first, there's none.
		_ = os.SameFile(before, before) // On Windows, only this reads the file's ID.

		err := files.Replace(path, []byte(want))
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
		if files.Replace(path, nil) == nil {
			t.Errorf("Replace wrote %s", path)
		}
	}

	left, err := filepath.Glob(filepath.Join(folder, ".new-*"))
	if err != nil || len(left) > 0 {
		t.Errorf("Replace left %v: %v", left, err)
	}
}
