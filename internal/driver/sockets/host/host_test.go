// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package host_test

import (
	"io"
	"net"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/sockets"
	"go.tbhb.dev/afakt/internal/driver/sockets/host"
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

	driver := host.New()
	listener, err := driver.Listen(t.Context(), "s")

	client, server := ends(t, listener, err)
	if server == nil {
		return
	}

	if !driver.SameUser(client) || !driver.SameUser(server) {
		t.Error("this user isn't at both ends of its own connection")
	}

	err = server.Close()
	if err != nil || driver.SameUser(server) {
		t.Errorf("a closed connection has a user: %v", err)
	}

	tcp, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")

	remote, _ := ends(t, tcp, err)
	if driver.SameUser(remote) {
		t.Error("a TCP connection has a user")
	}
}

// Stand-ins for the system's answer show the users that a test can't have.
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
