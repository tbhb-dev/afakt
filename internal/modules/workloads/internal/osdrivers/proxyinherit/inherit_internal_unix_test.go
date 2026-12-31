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

// The proxy gets the guest's connections from the first descriptor, those to
// the server from the second, and the supervisor's socket from the third.
func TestOpenKeepsTheirOrder(t *testing.T) {
	t.Parallel()

	guestsAt, guestsFar := socket(t)
	serversAt, _ := socket(t)
	controlAt, controlFar := socket(t)

	guests, servers, control, err := open(guestsAt, serversAt, controlAt)
	if err != nil || guests == nil || servers == nil || control == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _, _, _ = guests.Close(), servers.Close(), control.Close() })

	write(t, controlFar, control, "from the supervisor")

	connectionAt, connectionFar := socket(t)
	file := os.NewFile(connectionAt, "guest")

	defer func() { _ = file.Close() }()

	sent := make(chan error, 1)

	go func() { sent <- sockets.Pass(guestsFar, file) }()

	guest, err := guests.Accept()
	if err != nil || guest == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = guest.Close() })

	err = <-sent
	if err != nil {
		t.Fatal(err)
	}

	write(t, connectionFar, guest, "from the guest")
}

// Without the supervisor's socket, the proxy lets go of the guest's connections,
// and says which one it lacks.
func TestOpenWithoutTheSupervisorsSocket(t *testing.T) {
	t.Parallel()

	guestsAt, guestsFar := socket(t)

	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	// A copy, because open closes the descriptor that it gets.
	notASocket, err := syscall.Dup(int(file.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	serversAt, _ := socket(t)

	guests, servers, control, err := open(guestsAt, serversAt, uintptr(notASocket))
	if guests != nil || servers != nil || control != nil || err == nil ||
		!strings.Contains(err.Error(), "the supervisor's socket") {
		t.Fatalf("got %v, %v, %v and %v", guests, servers, control, err)
	}

	_, err = guestsFar.Read(make([]byte, 1))
	if !errors.Is(err, io.EOF) {
		t.Errorf("the socket for the guest's connections stayed open: %v", err)
	}
}
