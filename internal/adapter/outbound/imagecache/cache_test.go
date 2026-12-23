// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagecache_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagecache"
	"go.tbhb.dev/afakt/internal/support/files"
)

const size = 10

// write makes a file of size bytes that was last used the given hours ago.
func write(t *testing.T, name string, hours int) {
	t.Helper()

	used := time.Now().Add(-time.Duration(hours) * time.Hour)

	err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o700),
		os.WriteFile(name, make([]byte, size), 0o400), os.Chtimes(name, used, used))
	if err != nil {
		t.Fatal(err)
	}
}

func use(t *testing.T, dir string) *files.Lock {
	t.Helper()

	held, err := imagecache.Use(dir)
	if err != nil {
		t.Error(err)
		panic(err) // nilaway doesn't know that t.Fatal ends the test.
	}

	return held
}

func clean(t *testing.T, dir string, limit int64) {
	t.Helper()

	err := imagecache.Clean(dir, limit)
	if err != nil {
		t.Fatal(err)
	}
}

func check(t *testing.T, dir string, present bool, names ...string) {
	t.Helper()

	for _, name := range names {
		_, err := os.Stat(filepath.Join(dir, name))
		if present && err != nil || !present && !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: want present %t, got %v", name, present, err)
		}
	}
}

func TestOldestGoesFirst(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	_ = use(t, dir).Unlock()

	write(t, filepath.Join(dir, "images/old"), 3)
	write(t, filepath.Join(dir, "blobs/older"), 4)
	write(t, filepath.Join(dir, "blobs/new"), 1)

	clean(t, dir, 3*size)
	check(t, dir, true, "blobs/older", "images/old", "blobs/new")

	clean(t, dir, size)
	check(t, dir, false, "blobs/older", "images/old")
	check(t, dir, true, "blobs/new")
}

func TestWorkloadsKeepWhatTheyUse(t *testing.T) {
	t.Parallel()

	dir, state := t.TempDir(), t.TempDir()
	_ = use(t, dir).Unlock()

	for _, name := range []string{"running", "stopped", "lost", "deleted"} {
		folder := filepath.Join(state, name)
		write(t, filepath.Join(folder, "owner"), 0)
		write(t, filepath.Join(dir, "images", name), 1)

		err := imagecache.Record(dir, folder, []string{"images/" + name})
		if err != nil {
			t.Fatal(err)
		}
	}

	write(t, filepath.Join(state, "stopped", "managed"), 0)

	supervisor, err := files.TryLock(filepath.Join(state, "running", "owner"), files.Exclusive)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = supervisor.Unlock() }()

	err = os.RemoveAll(filepath.Join(state, "deleted"))
	if err != nil {
		t.Fatal(err)
	}

	clean(t, dir, 0)
	check(t, dir, true, "images/running", "images/stopped")
	check(t, dir, false, "images/lost", "images/deleted")

	links, err := os.ReadDir(filepath.Join(dir, "workloads"))
	if err != nil || len(links) != 3 {
		t.Fatalf("links: %v, %v", links, err)
	}
}

func TestUseAndWritersHoldOff(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	held := use(t, dir)

	write(t, filepath.Join(dir, "images/disk"), 1)
	write(t, filepath.Join(dir, "partial/written"), 1)
	write(t, filepath.Join(dir, "partial/broken"), 1)

	clean(t, dir, 0)
	check(t, dir, true, "images/disk", "partial/broken")

	err := held.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	writer, err := files.TryLock(filepath.Join(dir, "partial/written"), files.Exclusive)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = writer.Unlock() }()

	// A folder that doesn't belong there doesn't stop the cleanup.
	err = os.Mkdir(filepath.Join(dir, "partial/stray"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	// A partial file goes even under the limit.
	clean(t, dir, imagecache.Limit)
	check(t, dir, false, "partial/broken")
	check(t, dir, true, "partial/written", "images/disk")

	// Nor does it stop the cleanup by size.
	clean(t, dir, 0)
	check(t, dir, false, "images/disk")
}
