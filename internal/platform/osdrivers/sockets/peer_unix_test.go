// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets_test

import (
	"net"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// ends returns both ends of a connection to listener, and closes them after the test.
func ends(t *testing.T, listener net.Listener, err error) (net.Conn, net.Conn) {
	t.Helper()

	if err != nil || listener == nil {
		t.Fatal(err)

		return nil, nil
	}

	address := listener.Addr()

	client, err := new(net.Dialer).DialContext(t.Context(), address.Network(), address.String())
	if err != nil {
		t.Fatal(err)

		return nil, nil
	}

	server, err := listener.Accept()
	if err != nil {
		t.Fatal(err)

		return nil, nil
	}

	t.Cleanup(func() { _, _, _ = client.Close(), server.Close(), listener.Close() })

	return client, server
}

// The connections are real, and so are the users.
func TestPeer(t *testing.T) {
	t.Chdir(t.TempDir()) // The whole path is too long for a socket.

	listener, err := sockets.Listen(t.Context(), "s")

	client, server := ends(t, listener, err)
	if server == nil {
		return
	}

	if !sockets.SameUser(client) || !sockets.SameUser(server) {
		t.Error("this user isn't at both ends of its own connection")
	}

	own, ok := client.(*net.UnixConn)
	if !ok || sockets.PeerChecker()(own) != nil {
		t.Error("the check that was made before doesn't take this user")
	}

	err = server.Close()
	if err != nil || sockets.SameUser(server) {
		t.Errorf("a closed connection has a user: %v", err)
	}

	tcp, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")

	remote, _ := ends(t, tcp, err)
	if sockets.SameUser(remote) || sockets.SameUser(nil) {
		t.Error("a TCP connection or none has a user")
	}
}
