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
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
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

	held, err := imagecache.Use(t.Context(), dir)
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

// While the server uses the cache, no cleanup removes anything. Its error names no path.
func TestCacheUse(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	release, err := imagecache.Cache{}.Use(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(dir, "blobs/one"), 1)
	clean(t, dir, 0)
	check(t, dir, true, "blobs/one")
	release()
	clean(t, dir, 0)
	check(t, dir, false, "blobs/one")

	file := filepath.Join(dir, "file")
	write(t, file, 1)

	_, err = imagecache.Cache{}.Use(t.Context(), file)
	if err == nil || err.Error() != "image-pull-failed: the cache can't be used" {
		t.Errorf("a file as the cache: %v", err)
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

	for _, name := range []string{"running", "lost", "deleted"} {
		folder := filepath.Join(state, name)

		err := errors.Join(
			os.Mkdir(folder, 0o700),
			atomicfile.Create(filepath.Join(folder, "owner")),
		)
		if err != nil {
			t.Fatal(err)
		}

		write(t, filepath.Join(dir, "images", name), 1)

		err = imagecache.Record(dir, folder, []string{"images/" + name})
		if err != nil {
			t.Fatal(err)
		}
	}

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
	check(t, dir, true, "images/running")
	check(t, dir, false, "images/lost", "images/deleted")
	checkFolderRecords(t, filepath.Join(dir, "workload-folders"), state)
}

func checkFolderRecords(t *testing.T, dir, state string) {
	t.Helper()

	records, err := os.ReadDir(dir)
	if err != nil || len(records) != 2 {
		t.Fatalf("workload folder records: %v, %v", records, err)
	}

	for _, record := range records {
		data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, record.Name())))
		if err != nil || !record.Type().IsRegular() || filepath.Dir(string(data)) != state {
			t.Fatalf("record %s: %q, %v", record.Name(), data, err)
		}
	}
}

func TestUseHoldsOff(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	held := use(t, dir)

	write(t, filepath.Join(dir, "images/disk"), 1)
	write(t, filepath.Join(dir, "partial/broken"), 1)

	err := atomicfile.Create(filepath.Join(dir, "partial/broken.lock"))
	if err != nil {
		t.Fatal(err)
	}

	clean(t, dir, 0)
	check(t, dir, true, "images/disk", "partial/broken", "partial/broken.lock")

	err = held.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	// Partial files and their locks go even under the limit.
	clean(t, dir, imagecache.Limit)
	check(t, dir, false, "partial/broken", "partial/broken.lock")
	check(t, dir, true, "images/disk")
}

// The cache of a server cleans up as Clean does, and its error names no path.
func TestCacheClean(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	err := use(t, dir).Unlock()
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(dir, "partial/half"), 1)
	write(t, filepath.Join(dir, "blobs/whole"), 1)

	err = imagecache.Cache{}.Clean(dir)
	if err != nil {
		t.Fatal(err)
	}

	check(t, dir, false, "partial/half")
	check(t, dir, true, "blobs/whole")

	// A file where a folder belongs.
	err = errors.Join(os.Remove(filepath.Join(dir, "partial")),
		os.WriteFile(filepath.Join(dir, "partial"), nil, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	err = imagecache.Cache{}.Clean(dir)
	if err == nil || err.Error() != "image-pull-failed: the cache can't be used" {
		t.Errorf("a broken cache: %v", err)
	}
}
