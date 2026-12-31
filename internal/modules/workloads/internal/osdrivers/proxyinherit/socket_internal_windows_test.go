// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyinherit

import (
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// ends is a connected pair: a socket of this process as the proxy makes one, and the other end.
type ends struct {
	socket *socket
	client net.Conn
}

func duplicated(t *testing.T) ends {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return ends{}
	}

	t.Cleanup(func() { _ = listener.Close() })

	client, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	if err != nil || client == nil {
		t.Fatal(err)

		return ends{}
	}

	t.Cleanup(func() { _ = client.Close() })

	accepted, err := listener.Accept()
	if err != nil || accepted == nil {
		t.Fatal(err)

		return ends{}
	}

	made := copied(t, accepted)

	// The copy lives on without the socket that was accepted.
	err = accepted.Close()
	if err != nil {
		t.Fatal(err)
	}

	return ends{socket: made, client: client}
}

// copied is the socket of conn, duplicated into this process.
func copied(t *testing.T, conn net.Conn) *socket {
	t.Helper()

	raw, ok := conn.(syscall.Conn)
	if !ok {
		t.Fatal("no raw socket")

		return nil
	}

	control, err := raw.SyscallConn()
	if err != nil || control == nil {
		t.Fatal(err)

		return nil
	}

	var (
		info   windows.WSAProtocolInfo
		failed error
	)

	err = control.Control(func(fd uintptr) {
		failed = windows.WSADuplicateSocket(
			windows.Handle(fd),
			windows.GetCurrentProcessId(),
			&info,
		)
	})
	if err = errors.Join(err, failed); err != nil {
		t.Fatal(err)
	}

	handle, err := windows.WSASocket(
		fromInfo,
		fromInfo,
		fromInfo,
		&info,
		0,
		windows.WSA_FLAG_OVERLAPPED,
	)
	if err != nil {
		t.Fatal(err)
	}

	made, err := newSocket(handle)
	if err != nil || made == nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() { _ = made.Close() })

	return made
}

// reading starts a read, and returns what it ends with.
func reading(conn net.Conn) <-chan error {
	ended := make(chan error, 1)

	go func() {
		_, err := conn.Read(make([]byte, 1))
		ended <- err
	}()

	return ended
}

func ended(t *testing.T, read <-chan error) error {
	t.Helper()

	select {
	case err := <-read:
		return err
	case <-time.After(10 * time.Second):
		t.Fatal("the read didn't end")

		return nil
	}
}

func timedOut(err error) bool {
	var timeout net.Error

	return errors.As(err, &timeout) && timeout.Timeout() && errors.Is(err, os.ErrDeadlineExceeded)
}

// Liveness: a deadline ends a read that's going and one that starts later, and a later deadline lets reads go on.
func TestSocketDeadline(t *testing.T) {
	t.Parallel()

	pair := duplicated(t)
	conn, client := pair.socket, pair.client
	read := reading(conn)

	time.Sleep(100 * time.Millisecond) // Let the read start. Either way it has to end.

	err := conn.SetDeadline(time.Now().Add(100 * time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}

	if err = ended(t, read); !timedOut(err) {
		t.Fatal("a read that was going:", err)
	}

	if err = ended(t, reading(conn)); !timedOut(err) {
		t.Fatal("a read after the deadline:", err)
	}

	_, err = conn.Write([]byte("late"))
	if !timedOut(err) {
		t.Fatal("a write after the deadline:", err)
	}

	err = conn.SetDeadline(time.Time{})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Write([]byte("x"))
	if err != nil {
		t.Fatal(err)
	}

	if err = ended(t, reading(conn)); err != nil {
		t.Fatal("a read without a deadline:", err)
	}
}

// Liveness: a close ends a read that's going, and the other end's close reads as the end.
func TestSocketClose(t *testing.T) {
	t.Parallel()

	pair := duplicated(t)
	conn, client := pair.socket, pair.client
	read := reading(conn)

	time.Sleep(100 * time.Millisecond)

	err := conn.Close()
	if err != nil {
		t.Fatal(err)
	}

	if err = ended(t, read); !errors.Is(err, net.ErrClosed) {
		t.Fatal("a read that was going:", err)
	}

	_, err = conn.Write([]byte("x"))
	if !errors.Is(err, net.ErrClosed) || !errors.Is(conn.SetDeadline(time.Time{}), net.ErrClosed) {
		t.Fatal("after the close:", err)
	}

	err = client.SetDeadline(time.Now().Add(10 * time.Second))
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Read(make([]byte, 1))
	if !errors.Is(err, io.EOF) {
		t.Fatal("the other end:", err)
	}

	pair = duplicated(t)
	conn, client = pair.socket, pair.client

	err = client.Close()
	if err != nil {
		t.Fatal(err)
	}

	if err = ended(t, reading(conn)); !errors.Is(err, io.EOF) {
		t.Fatal("after the other end's close:", err)
	}
}
