// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package sockets_test

import (
	"io"
	"net"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/sockets"
)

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
