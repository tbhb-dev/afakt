// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets_test

import (
	"errors"
	"net"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

func TestSockets(t *testing.T) {
	t.Chdir(t.TempDir()) // The whole path can be too long for a socket.

	const path = "s"

	listener, err := sockets.Listen(t.Context(), path)
	if err != nil {
		t.Fatal(err)

		return
	}

	client, err := new(net.Dialer).DialContext(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)

		return
	}

	if sockets.SameUser(client) {
		t.Error("SameUser names a user that the system can't name")
	}

	_, err = sockets.Peer(0)
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("the user at the other end: %v", err)
	}

	check(t, errors.Join(client.Close(), listener.Close()))
	check(t, os.WriteFile(path, nil, 0o600))

	_, err = sockets.Listen(t.Context(), path)
	if err == nil {
		t.Error("Listen takes the place of a file")
	}

	_, err = os.Lstat(path)
	check(t, err)
}
