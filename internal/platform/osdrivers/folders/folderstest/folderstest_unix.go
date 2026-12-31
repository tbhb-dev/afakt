// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

// Package folderstest makes folders for the tests of a socket, and reads and changes who can
// open them, the way of the system that a test runs on.
package folderstest

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

// ListDecides says whether a folder's access list alone keeps others from a socket in it, as
// on Windows. Elsewhere, the socket's mode and the system's word on who connects do.
const ListDecides = false

const privateMode = 0o700 // The owner alone.

// ErrNotPrivate reports a folder whose access list isn't the one of a private folder. Only a
// system where the list decides returns it.
var ErrNotPrivate = errors.New("this system has no access list to check")

// Short returns a new folder that only this user can open, with a path that's short enough
// for a socket in it.
func Short(tb testing.TB) string {
	tb.Helper()

	//nolint:usetesting // A path below Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	if err != nil {
		tb.Fatal(err)
	}

	tb.Cleanup(func() {
		err := os.RemoveAll(folder)
		if err != nil {
			tb.Error(err)
		}
	})

	return folder
}

// ShortAbsolute is Short with a whole path, for a program that takes no other.
func ShortAbsolute(tb testing.TB) string {
	tb.Helper()

	return Short(tb)
}

// Open lets every user read the folder, by its access list. It skips a test on a system
// without such a list to change.
func Open(tb testing.TB, _ string) {
	tb.Helper()
	tb.Skip("this system has no access list to change")
}

// Rules returns who can open the folder, as a text that's equal for equal rules.
func Rules(tb testing.TB, folder string) string {
	tb.Helper()

	info, err := os.Lstat(folder)
	if err != nil {
		tb.Fatal(err)

		return ""
	}

	return info.Mode().String()
}

// Private returns what Rules returns for a folder that only this user can open.
func Private(testing.TB) string { return (fs.ModeDir | privateMode).String() }
