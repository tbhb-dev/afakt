// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets

import (
	"errors"
	"io"
	"net"
	"os"
	"testing"
)

func TestCheckUser(t *testing.T) {
	t.Parallel()

	const uid = 7

	// Any open file will do for a lookup that doesn't look.
	conn, err := os.Open(os.DevNull)
	check(t, err)

	expect := func(peer int, unknown, want error) {
		t.Helper()

		err := checkUser(conn, uid, func(uintptr) (int, error) { return peer, unknown })
		if !errors.Is(err, want) {
			t.Errorf("user %d, %v: got %v, want %v", peer, unknown, err, want)
		}
	}

	expect(uid, nil, nil)
	expect(uid+1, nil, os.ErrPermission)
	expect(uid, io.ErrUnexpectedEOF, io.ErrUnexpectedEOF)
	check(t, conn.Close())

	root := func(uintptr) (int, error) { return 0, nil }
	if checkUser(new(net.UnixConn), 0, root) == nil {
		t.Error("a missing connection has a user")
	}
}

// The system names the real user at the other end, so another one is refused.
func TestOtherUser(t *testing.T) {
	t.Parallel()

	path := place(t)

	listener, err := listenOwned(t.Context(), path, everything)
	check(t, err)

	defer func() { _ = listener.Close() }()

	conn, err := Dial(t.Context(), path)
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = conn.Close() }()

	same := checkUser(conn, os.Geteuid(), peer)
	different := checkUser(conn, os.Geteuid()+1, peer)

	if same != nil || !errors.Is(different, os.ErrPermission) {
		t.Errorf("same user %v, different user %v", same, different)
	}
}

// Safety: a client trusts no socket that belongs to another user.
func TestOtherOwner(t *testing.T) {
	t.Parallel()

	found, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)

		return
	}

	check(t, checkOwnedBy(found, os.Geteuid()))

	err = checkOwnedBy(found, os.Geteuid()+1)
	if !errors.Is(err, os.ErrPermission) {
		t.Errorf("another user's socket: %v", err)
	}
}
