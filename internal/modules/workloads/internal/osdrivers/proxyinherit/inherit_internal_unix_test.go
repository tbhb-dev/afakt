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

// Without the supervisor's or the server's socket, the proxy lets go of the
// earlier sockets, and says which one it lacks.
func TestOpenWithoutALaterSocket(t *testing.T) {
	t.Parallel()

	for name, badServers := range map[string]bool{
		"without the supervisor's socket": false,
		"without the server's socket":     true,
	} {
		t.Run(name, func(t *testing.T) {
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

			var (
				controlAt, serversAt uintptr
				controlFar           net.Conn
				want                 string
			)

			if badServers {
				controlAt, controlFar = socket(t)
				serversAt, want = uintptr(notASocket), "the server's connections"
			} else {
				controlAt, serversAt, want = uintptr(notASocket), 0, "the supervisor's socket"
			}

			guests, control, servers, err := open(guestsAt, controlAt, serversAt)
			if guests != nil || control != nil || servers != nil || err == nil ||
				!strings.Contains(err.Error(), want) {
				t.Fatalf("got %v, %v, %v and %v", guests, control, servers, err)
			}

			_, err = guestsFar.Read(make([]byte, 1))
			if !errors.Is(err, io.EOF) {
				t.Errorf("the socket for the guest's connections stayed open: %v", err)
			}

			if controlFar != nil {
				_, err = controlFar.Read(make([]byte, 1))
				if !errors.Is(err, io.EOF) {
					t.Errorf("the supervisor's socket stayed open: %v", err)
				}
			}
		})
	}
}
