// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets_test

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"testing"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// The audit log refuses a longer actor, and with it the change that the actor asks for.
func TestSelf(t *testing.T) {
	t.Parallel()

	name, err := sockets.Self()
	if err != nil || name == "" || utf8.RuneCountInString(name) > 32 {
		t.Errorf("this user is %q: %v", name, err)
	}
}

// A connection that isn't there has nobody at the other end, on any system.
func TestNoConnection(t *testing.T) {
	t.Parallel()

	if sockets.CheckPeer(new(net.UnixConn)) == nil || sockets.SameUser(nil) {
		t.Error("a missing connection has a user")
	}
}

// Safety: a client trusts only a socket. It takes no other file for one, and no missing one.
func TestCheckOwner(t *testing.T) {
	t.Chdir(t.TempDir()) // A whole path below it is too long for a socket.
	t.Chdir(folderstest.Short(t))

	err := sockets.CheckOwner("s")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no file: %v", err)
	}

	err = os.WriteFile("f", nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = sockets.CheckOwner("f")
	if !errors.Is(err, sockets.ErrNotSocket) {
		t.Errorf("a normal file: %v", err)
	}

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: "s", Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	err = sockets.CheckOwner("s")
	if err != nil {
		t.Errorf("this user's socket: %v", err)
	}
}
