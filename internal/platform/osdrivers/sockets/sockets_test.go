// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets_test

import (
	"errors"
	"io"
	"net"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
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
