// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"testing"
)

// socketFolder returns a private folder whose path is short enough for a socket.
func socketFolder(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, os.RemoveAll(folder)) })

	return folder
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// leaveSocket leaves a socket file behind, as a killed server does.
func leaveSocket(t *testing.T, path string) {
	t.Helper()

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	requireOK(t, err)
	listener.SetUnlinkOnClose(false)
	requireOK(t, listener.Close())
}

func mine(os.FileInfo) bool { return true }

func TestSocketInUse(t *testing.T) {
	t.Parallel()

	path := filepath.Join(socketFolder(t), "server.sock")

	first, err := ListenSocket(t.Context(), path, mine)
	requireOK(t, err)

	defer func() { _ = first.Close() }()

	before, err := os.Lstat(path)
	if err != nil || before.Mode() != fs.ModeSocket|socketMode {
		t.Fatalf("new socket: %v, %v", before, err)
	}

	_, err = ListenSocket(t.Context(), path, mine)
	if !errors.Is(err, errSocketInUse) {
		t.Errorf("second server: %v", err)
	}

	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Errorf("socket of the first server: %v, %v", after, err)
	}
}

// A leftover goes only if it and its folder are the user's, and nobody else can write
// there.
func TestSocketKept(t *testing.T) {
	t.Parallel()

	folder := socketFolder(t)
	leftover := filepath.Join(folder, "leftover")
	leaveSocket(t, leftover)

	file, link := filepath.Join(folder, "file"), filepath.Join(folder, "link")
	shared := filepath.Join(folder, "shared")

	requireOK(t, os.WriteFile(file, nil, socketMode))
	requireOK(t, os.Symlink(leftover, link))
	requireOK(t, os.Mkdir(shared, 0o755)) // #nosec G301 -- Others can read this folder.

	open := filepath.Join(shared, "server.sock")
	leaveSocket(t, open)

	notTheFolder := func(info os.FileInfo) bool { return !info.IsDir() }
	notTheSocket := func(info os.FileInfo) bool { return info.IsDir() }

	for name, test := range map[string]struct {
		path  string
		owned func(os.FileInfo) bool
		want  error
	}{
		"a file":                 {file, mine, errNotSocket},
		"a link":                 {link, mine, errNotSocket},
		"an open folder":         {open, mine, errKeptSocket},
		"another user's folder":  {leftover, notTheFolder, errKeptSocket},
		"another user's socket":  {leftover, notTheSocket, errKeptSocket},
	} {
		_, err := ListenSocket(t.Context(), test.path, test.owned)

		_, missing := os.Lstat(test.path)
		if !errors.Is(err, test.want) || missing != nil {
			t.Errorf("%s: got %v, want %v and the file: %v", name, err, test.want, missing)
		}
	}

	seen, err := os.Lstat(leftover)
	if err != nil || seen == nil {
		t.Fatal(err)

		return
	}

	// Another server took the path after the probe.
	requireOK(t, os.Remove(leftover))
	leaveSocket(t, leftover)

	err = removeSocket(leftover, seen, mine)
	if !errors.Is(err, errKeptSocket) {
		t.Errorf("replaced socket: %v", err)
	}

	// Nothing answers, and it's the user's in a private folder.
	listener, err := ListenSocket(t.Context(), leftover, mine)
	if err != nil || listener == nil {
		t.Fatal(err)

		return
	}

	requireOK(t, listener.Close())
}
