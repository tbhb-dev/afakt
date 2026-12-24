// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package server

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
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

// leaveSocket leaves a socket file behind, as a killed server does.
func leaveSocket(t *testing.T, path string) {
	t.Helper()

	listener, err := net.ListenUnix(unixNetwork, &net.UnixAddr{Name: path, Net: unixNetwork})
	requireOK(t, err)
	listener.SetUnlinkOnClose(false)
	requireOK(t, listener.Close())
}

func TestLeftoverSocket(t *testing.T) {
	t.Parallel()

	// afakt makes its own folder private before it looks for a leftover.
	runtime := filepath.Join(socketFolder(t), "run")
	requireOK(t, os.Mkdir(runtime, 0o755)) // #nosec G301 -- Exercise the repair.

	cfg := listenerConfig("127.0.0.1", filepath.Join(runtime, "server.sock"))
	cfg.Folders.Runtime = runtime

	leaveSocket(t, cfg.Server.Socket)
	checkListeners(t, cfg, 2)

	info, err := os.Stat(runtime)
	if err != nil || info.Mode().Perm() != folderMode {
		t.Errorf("folder after the start: %v, %v", info, err)
	}
}

func TestSocketInUse(t *testing.T) {
	t.Parallel()

	path := filepath.Join(socketFolder(t), "server.sock")

	first, err := listenSocket(t.Context(), path)
	requireOK(t, err)

	defer func() { _ = first.Close() }()

	before, err := os.Lstat(path)
	if err != nil || before.Mode() != fs.ModeSocket|socketMode {
		t.Fatalf("new socket: %v, %v", before, err)
	}

	err = serveAll(t.Context(), nil, []endpoint{{unixNetwork, path, nil}}, nil)
	if !errors.Is(err, errSocketInUse) || !strings.Contains(err.Error(), path) ||
		!strings.Contains(err.Error(), "server-already-running") {
		t.Errorf("second server: %v", err)
	}

	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(before, after) {
		t.Errorf("socket of the first server: %v, %v", after, err)
	}
}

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

	for path, want := range map[string]error{
		file: errNotSocket, link: errNotSocket, open: errKeptSocket,
	} {
		before, err := os.Lstat(path)
		requireOK(t, err)

		_, err = listenSocket(t.Context(), path)
		if !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", path, err, want)
		}

		after, err := os.Lstat(path)
		if err != nil || !os.SameFile(before, after) {
			t.Errorf("%s changed: %v, %v", path, after, err)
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

	err = removeSocket(leftover, seen)
	if !errors.Is(err, errKeptSocket) {
		t.Errorf("replaced socket: %v", err)
	}

	root, err := os.Lstat("/")
	if err != nil || owned(root) != (os.Geteuid() == 0) {
		t.Errorf("owner of the root folder: %v", err)
	}
}
