// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// everything stands for a computer where each file belongs to this user.
func everything(fs.FileInfo) bool { return true }

// place returns the path of a socket in a private folder of its own.
func place(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // A test's own folder is too long for a socket on macOS.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	check(t, err)
	t.Cleanup(func() { check(t, os.RemoveAll(folder)) })

	return filepath.Join(folder, "s")
}

// leave leaves a socket file behind, as a killed program does.
func leave(t *testing.T, path string) {
	t.Helper()

	listener, err := net.ListenUnix(unixNetwork, &net.UnixAddr{Name: path, Net: unixNetwork})
	check(t, err)
	listener.SetUnlinkOnClose(false)
	check(t, listener.Close())
}

func inspect(t *testing.T, path string) fs.FileInfo {
	t.Helper()

	info, err := os.Lstat(path)
	check(t, err)

	return info
}

func TestLeftoverSocket(t *testing.T) {
	t.Parallel()

	path := place(t)
	leave(t, path)

	listener, err := listenOwned(t.Context(), path, everything)
	if err != nil {
		t.Fatal(err)

		return
	}

	info, err := os.Lstat(path)
	if err != nil || info.Mode() != fs.ModeSocket|socketMode {
		t.Errorf("the new socket: %v, %v", info, err)
	}

	conn, err := new(net.Dialer).DialContext(t.Context(), unixNetwork, path)
	if err != nil {
		t.Fatal(err)

		return
	}

	check(t, errors.Join(conn.Close(), listener.Close()))

	_, err = os.Lstat(path)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the socket after a normal end: %v", err)
	}
}

func TestSocketInUse(t *testing.T) {
	t.Parallel()

	path := place(t)
	first, err := listenOwned(t.Context(), path, everything)
	check(t, err)

	defer func() { _ = first.Close() }()

	before := inspect(t, path)

	_, err = listenOwned(t.Context(), path, everything)
	if !errors.Is(err, ErrInUse) || !os.SameFile(before, inspect(t, path)) {
		t.Errorf("a second program on the same socket: %v", err)
	}
}

// Each case breaks one condition for deleting the file.
func TestSocketKept(t *testing.T) {
	t.Parallel()

	for title, test := range map[string]struct {
		ended   bool // Whether the caller has stopped waiting.
		prepare func(t *testing.T, path string) string
		owned   func(fs.FileInfo) bool
		want    error
	}{
		"normal file": {false, func(t *testing.T, path string) string {
			t.Helper()
			check(t, os.WriteFile(path, nil, socketMode))

			return path
		}, everything, ErrNotSocket},
		"link to a socket": {false, func(t *testing.T, path string) string {
			t.Helper()
			leave(t, path)
			check(t, os.Symlink(path, path+".link"))

			return path + ".link"
		}, everything, ErrNotSocket},
		"no answer in time": {true, leftover, everything, context.Canceled},
		"folder for others": {false, func(t *testing.T, path string) string {
			t.Helper()
			leave(t, path)
			check(t, os.Chmod(filepath.Dir(path), 0o755)) // #nosec G302 -- The server must refuse a folder for others.

			return path
		}, everything, ErrKept},
		"folder behind a link": {false, func(t *testing.T, path string) string {
			t.Helper()
			leave(t, path)
			check(t, os.Symlink(filepath.Dir(path), path+".folder"))

			return filepath.Join(path+".folder", filepath.Base(path))
		}, everything, ErrKept},
		"folder of another user": {
			false, leftover,
			func(info fs.FileInfo) bool { return !info.IsDir() }, ErrKept,
		},
		"socket of another user": {false, leftover, fs.FileInfo.IsDir, ErrKept},
	} {
		path := test.prepare(t, place(t))
		before := inspect(t, path)

		ctx, cancel := context.WithCancel(t.Context())
		if test.ended {
			cancel()
		}

		_, err := listenOwned(ctx, path, test.owned)

		cancel()

		if !errors.Is(err, test.want) || !os.SameFile(before, inspect(t, path)) {
			t.Errorf("%s: %v, want %v and the file", title, err, test.want)
		}
	}
}

func leftover(t *testing.T, path string) string {
	t.Helper()
	leave(t, path)

	return path
}

// Something can take the path between the refused connection and the deletion.
func TestReplacedSocket(t *testing.T) {
	t.Parallel()

	path := place(t)
	leave(t, path)

	refused, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)

		return
	}

	expect := func(what string, want error) {
		t.Helper()

		err := remove(path, refused, everything)
		if !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", what, err, want)
		}
	}

	// The old file stays, so that the new one can't get its inode.
	check(t, os.Rename(path, path+".old"))
	expect("a missing socket", fs.ErrNotExist)

	leave(t, path)
	check(t, os.Chtimes(path, refused.ModTime(), refused.ModTime()))
	expect("another file with the same time", ErrKept)

	later := refused.ModTime().Add(time.Second)

	check(t, os.Rename(path+".old", path))
	check(t, os.Chtimes(path, later, later))
	expect("the same inode with another time", ErrKept)

	check(t, os.Chtimes(path, refused.ModTime(), refused.ModTime()))
	expect("the refused socket", nil)
}

func TestUnreadablePath(t *testing.T) {
	t.Parallel()

	file := place(t)
	check(t, os.WriteFile(file, nil, socketMode))

	_, err := listenOwned(t.Context(), filepath.Join(file, "s"), everything)
	if !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("a socket below a file: %v", err)
	}
}

func TestUnsecuredSocketCloses(t *testing.T) {
	t.Parallel()

	path := place(t)

	listener, err := listenOwned(t.Context(), path, everything)
	if err != nil {
		t.Fatal(err)

		return
	}

	err = secure(listener, path+".missing")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a socket whose mode can't change: %v", err)
	}

	_, err = listener.Accept()
	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("the listener is still open: %v", err)
	}
}

func TestOwned(t *testing.T) {
	t.Parallel()

	mine, err := os.Lstat(t.TempDir())
	if err != nil || !owned(mine) {
		t.Errorf("a folder of this user: %v", err)
	}

	root, err := os.Lstat("/")
	if err != nil || owned(root) != (os.Geteuid() == 0) {
		t.Errorf("the root folder: %v", err)
	}
}
