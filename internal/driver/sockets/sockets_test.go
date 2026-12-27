// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets_test

import (
	"errors"
	"io"
	"net"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/sockets"
)

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func TestSameUser(t *testing.T) {
	t.Chdir(t.TempDir()) // The whole path is too long for a socket.

	answer := func(uid int, err error) func(uintptr) (int, error) {
		return func(uintptr) (int, error) { return uid, err }
	}
	user := os.Geteuid()

	// It has a file descriptor without another end.
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: "s", Net: "unixgram"})
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = conn.Close() }()

	for title, test := range map[string]struct {
		conn net.Conn
		peer func(uintptr) (int, error)
		want bool
	}{
		"this user":       {conn, answer(user, nil), true},
		"another user":    {conn, answer(user+1, nil), false},
		"an unknown user": {conn, answer(user, io.ErrUnexpectedEOF), false},
		"no Unix socket":  {new(net.TCPConn), answer(user, nil), false},
		"no connection":   {nil, answer(user, nil), false},
	} {
		if sockets.SameUser(test.conn, test.peer) != test.want {
			t.Errorf("%s: want %t", title, test.want)
		}
	}
}

func TestCheckPeer(t *testing.T) {
	t.Parallel()

	const uid = 7

	// Any open file will do for a lookup that doesn't look.
	conn, err := os.Open(os.DevNull)
	check(t, err)

	expect := func(peer int, unknown, want error) {
		t.Helper()

		err := sockets.CheckPeer(conn, uid, func(uintptr) (int, error) { return peer, unknown })
		if !errors.Is(err, want) {
			t.Errorf("user %d, %v: got %v, want %v", peer, unknown, err, want)
		}
	}

	expect(uid, nil, nil)
	expect(uid+1, nil, os.ErrPermission)
	expect(uid, io.ErrUnexpectedEOF, io.ErrUnexpectedEOF)
	check(t, conn.Close())

	root := func(uintptr) (int, error) { return 0, nil }
	if sockets.CheckPeer(new(net.UnixConn), 0, root) == nil {
		t.Error("a missing connection has a user")
	}
}
