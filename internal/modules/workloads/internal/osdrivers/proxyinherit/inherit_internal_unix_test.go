// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package proxyinherit

import (
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// socket returns a descriptor to hand over, and the connection at its other end.
func socket(t *testing.T) (uintptr, net.Conn) {
	t.Helper()

	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}

	file := os.NewFile(uintptr(pair[1]), "far")
	defer func() { _ = file.Close() }() // The connection has a copy.

	far, err := net.FileConn(file)
	if err != nil || far == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(err)
	}

	t.Cleanup(func() { _ = far.Close() })

	err = far.SetDeadline(time.Now().Add(10 * time.Second))
	if err != nil {
		t.Fatal(err)
	}

	return uintptr(pair[0]), far
}

// write writes text to a connection, and reads it at the other end.
func write(t *testing.T, from, other net.Conn, text string) {
	t.Helper()

	_, err := io.WriteString(from, text)
	if err != nil {
		t.Fatal(err)
	}

	got := make([]byte, len(text))

	_, err = io.ReadFull(other, got)
	if err != nil || string(got) != text {
		t.Errorf("read %q and %v; want %q", got, err, text)
	}
}

// The proxy gets the guest's connections from the first descriptor, the
// supervisor's socket from the second, and the server's connections from the third.
func TestOpenKeepsTheirOrder(t *testing.T) {
	t.Parallel()

	guestsAt, guestsFar := socket(t)
	controlAt, controlFar := socket(t)
	serversAt, serversFar := socket(t)

	guests, control, servers, err := open(guestsAt, controlAt, serversAt)
	if err != nil || guests == nil || control == nil || servers == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _, _, _ = guests.Close(), control.Close(), servers.Close() })

	write(t, controlFar, control, "from the supervisor")

	passAndRead(t, guestsFar, guests, "from the guest")
	passAndRead(t, serversFar, servers, "from the server")
}

func passAndRead(t *testing.T, far net.Conn, listener net.Listener, text string) {
	t.Helper()

	connectionAt, connectionFar := socket(t)
	file := os.NewFile(connectionAt, "passed")

	defer func() { _ = file.Close() }()

	sent := make(chan error, 1)

	go func() { sent <- sockets.Pass(far, file) }()

	got, err := listener.Accept()
	if err != nil || got == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = got.Close() })

	err = <-sent
	if err != nil {
		t.Fatal(err)
	}

	write(t, connectionFar, got, text)
}

// notASocket returns a duplicate of /dev/null's descriptor, which open closes.
func notASocket(t *testing.T) uintptr {
	t.Helper()

	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	// A copy, because open closes the descriptor that it gets.
	dup, err := syscall.Dup(int(file.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	return uintptr(dup)
}

func expectClosed(t *testing.T, name string, conn net.Conn) {
	t.Helper()

	_, err := conn.Read(make([]byte, 1))
	if !errors.Is(err, io.EOF) {
		t.Errorf("%s stayed open: %v", name, err)
	}
}

// Without the supervisor's socket, the proxy lets go of the guest's connections,
// and says which one it lacks.
func TestOpenWithoutTheSupervisorsSocket(t *testing.T) {
	t.Parallel()

	guestsAt, guestsFar := socket(t)

	guests, control, servers, err := open(guestsAt, notASocket(t), 0)
	if guests != nil || control != nil || servers != nil || err == nil ||
		!strings.Contains(err.Error(), "the supervisor's socket") {
		t.Fatalf("got %v, %v, %v and %v", guests, control, servers, err)
	}

	expectClosed(t, "the socket for the guest's connections", guestsFar)
}

// Without the server's socket, the proxy lets go of the guest's connections and
// the supervisor's socket, and says which one it lacks.
func TestOpenWithoutTheServersSocket(t *testing.T) {
	t.Parallel()

	guestsAt, guestsFar := socket(t)
	controlAt, controlFar := socket(t)

	guests, control, servers, err := open(guestsAt, controlAt, notASocket(t))
	if guests != nil || control != nil || servers != nil || err == nil ||
		!strings.Contains(err.Error(), "the server's connections") {
		t.Fatalf("got %v, %v, %v and %v", guests, control, servers, err)
	}

	expectClosed(t, "the socket for the guest's connections", guestsFar)
	expectClosed(t, "the supervisor's socket", controlFar)
}
