// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build windows

package sockets

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
)

// Something can take the path between the refused connection and the deletion.
func TestReplacedSocket(t *testing.T) {
	t.Chdir(t.TempDir())

	const path = `d\s`

	leave := func() {
		t.Helper()

		listener, err := net.ListenUnix(unixNetwork, &net.UnixAddr{Name: path, Net: unixNetwork})
		if err != nil {
			t.Fatal(err)

			return
		}

		listener.SetUnlinkOnClose(false)

		err = listener.Close()
		if err != nil {
			t.Fatal(err)
		}
	}

	err := folders.PrepareDirectory("d")
	if err != nil {
		t.Fatal(err)
	}

	leave()

	refused, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)

		return
	}

	expect := func(what string, want error) {
		t.Helper()

		err := remove(path, refused)
		if !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", what, err, want)
		}
	}

	// The old file stays, so that the new one can't get its ID.
	err = os.Rename(path, path+".old")
	if err != nil {
		t.Fatal(err)
	}

	expect("a missing socket", fs.ErrNotExist)
	leave()
	expect("another file", ErrKept)

	err = os.Rename(path+".old", path)
	if err != nil {
		t.Fatal(err)
	}

	expect("the refused socket", nil)
}
