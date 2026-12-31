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

// The proxy gets the guest's connection from the first descriptor, and the
// supervisor's from the second.
func TestOpenKeepsTheirOrder(t *testing.T) {
	t.Parallel()

	guestAt, guestFar := socket(t)
	controlAt, controlFar := socket(t)

	guest, control, err := open(guestAt, controlAt)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = guest.Close(), control.Close() })

	for want, ends := range map[string][2]net.Conn{
		"from the guest":      {guestFar, guest},
		"from the supervisor": {controlFar, control},
	} {
		_, err = io.WriteString(ends[0], want)
		if err != nil {
			t.Fatal(err)
		}

		got := make([]byte, len(want))

		_, err = io.ReadFull(ends[1], got)
		if err != nil || string(got) != want {
			t.Errorf("read %q and %v; want %q", got, err, want)
		}
	}
}

// Without the supervisor's socket, the proxy lets go of the guest's connection,
// and says which one it lacks.
func TestOpenWithoutTheSupervisorsSocket(t *testing.T) {
	t.Parallel()

	guestAt, guestFar := socket(t)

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

	guest, control, err := open(guestAt, uintptr(notASocket))
	if guest != nil || control != nil || err == nil ||
		!strings.Contains(err.Error(), "the supervisor's socket") {
		t.Fatalf("got %v, %v and %v", guest, control, err)
	}

	_, err = guestFar.Read(make([]byte, 1))
	if !errors.Is(err, io.EOF) {
		t.Errorf("the guest's connection stayed open: %v", err)
	}
}
