// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/driver/files:files_test --test_arg=-rapid.seed=SEED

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

// Wherever a search starts, it skips only zeros, and it never goes back.
func TestNextDataSkipsOnlyZeros(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "disk")

	rapid.Check(t, func(run *rapid.T) {
		want := make([]byte, rapid.IntRange(1, 1<<20).Draw(run, "size"))

		//nolint:gosec // Inside the test directory.
		file, err := os.Create(path)
		if err != nil {
			run.Fatal(err)
		}

		defer func() { _ = file.Close() }()

		// Without the mark, Windows has no holes to skip.
		err = errors.Join(files.MarkSparse(file), file.Truncate(int64(len(want))))

		for range rapid.IntRange(0, 4).Draw(run, "writes") {
			start := rapid.IntRange(0, len(want)-1).Draw(run, "start")
			part := want[start:min(len(want), start+rapid.IntRange(1, 1<<16).Draw(run, "length"))]
			copy(part, bytes.Repeat([]byte{1}, len(part)))

			_, writeErr := file.WriteAt(part, int64(start))
			err = errors.Join(err, writeErr)
		}

		if err != nil {
			run.Fatal(err)
		}

		offset := rapid.IntRange(0, len(want)-1).Draw(run, "offset")

		next, err := files.NextData(file, int64(offset))
		if errors.Is(err, io.EOF) {
			next, err = int64(len(want)), nil
		}

		if err != nil || next < int64(offset) || next > int64(len(want)) ||
			bytes.IndexByte(want[offset:next], 1) >= 0 {
			run.Fatalf("data from %d is at %d: %v", offset, next, err)
		}
	})
}

// Data counts as soon as it's written, also for a reader that may not write.
func TestNextDataFindsFreshData(t *testing.T) {
	t.Parallel()

	const (
		data = 1024
		size = 64 << 20
	)

	for name, mode := range map[string]os.FileMode{"writable": 0o600, "read-only": 0o400} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}

			defer func() { _ = root.Close() }()

			file, err := root.Create("disk")
			if err != nil {
				t.Fatal(err)
			}

			defer func() { _ = file.Close() }()

			reader, openErr := root.Open("disk")
			err = errors.Join(
				openErr, files.MarkSparse(file), file.Truncate(size), root.Chmod("disk", mode),
			)

			_, writeErr := file.WriteAt([]byte("data"), data)

			next, nextErr := files.NextData(reader, 0)

			err = errors.Join(err, writeErr, nextErr, reader.Close())
			if err != nil || next > data {
				t.Errorf("data from 0 is at %d: %v; want it at most at %d", next, err, data)
			}
		})
	}
}

// A clone has the bytes of its source. Where cloning isn't possible, there's no
// file, and a file that exists stays as it is.
func TestCloneFile(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	dest, taken := filepath.Join(folder, "to"), filepath.Join(folder, "taken")

	//nolint:gosec // Inside the test directory.
	source, err := os.Create(filepath.Join(folder, "from"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = source.Close() }()

	_, err = source.WriteString("disk")

	err = errors.Join(err, os.WriteFile(taken, []byte("kept"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	err = files.CloneFile(source, dest)
	got, readErr := os.ReadFile(dest) //nolint:gosec // Inside the test directory.

	cloned := err == nil && string(got) == "disk"
	if !cloned && (!errors.Is(err, files.ErrNoClone) || !errors.Is(readErr, os.ErrNotExist)) {
		t.Errorf("a clone holds %q: %v, %v", got, err, readErr)
	}

	err = files.CloneFile(source, taken)
	got, readErr = os.ReadFile(taken) //nolint:gosec // Inside the test directory.

	if err == nil || readErr != nil || string(got) != "kept" {
		t.Errorf("a clone over a file: %v, and it holds %q: %v", err, got, readErr)
	}
}

// Windows can't tell the user, so there it's an error, and no caller trusts that socket.
func TestSocketOwner(t *testing.T) {
	t.Chdir(t.TempDir()) // The whole path is too long for a socket.

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: "s", Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	user := os.Getuid() // Negative on Windows.

	owner, err := files.SocketOwner("s")
	if user < 0 && !errors.Is(err, errors.ErrUnsupported) ||
		user >= 0 && (err != nil || owner != user) {
		t.Errorf("the socket of user %d belongs to %d: %v", user, owner, err)
	}
}

// A failed search isn't the end of the file, or a copy would lose data. And a failed
// clone leaves no file.
func TestClosedFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "disk")

	file, err := os.Create(path) //nolint:gosec // Inside the test directory.
	if err != nil {
		t.Fatal(err)
	}

	err = file.Close()
	if err != nil {
		t.Fatal(err)
	}

	next, err := files.NextData(file, 0)
	if err == nil || errors.Is(err, io.EOF) {
		t.Errorf("data of a closed file is at %d: %v", next, err)
	}

	cloneErr := files.CloneFile(file, path+"-clone")

	_, err = os.Stat(path + "-clone")
	if cloneErr == nil || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a clone of a closed file: %v, and its file: %v", cloneErr, err)
	}
}
