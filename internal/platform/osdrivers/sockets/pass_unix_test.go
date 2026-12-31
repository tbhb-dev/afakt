// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets_test

import (
	"errors"
	"io"
	"net"
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// socketPair returns both ends of a new pair of connected Unix sockets.
func socketPair(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}

	near, far := os.NewFile(uintptr(pair[0]), "near"), os.NewFile(uintptr(pair[1]), "far")

	t.Cleanup(func() {
		_ = near.Close()
		_ = far.Close()
	})

	return near, far
}

func connection(t *testing.T, file *os.File) net.Conn {
	t.Helper()

	conn, err := net.FileConn(file)
	if err != nil || conn == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// passing sends file over to, and returns what Pass says once it returns.
func passing(to net.Conn, file *os.File) <-chan error {
	sent := make(chan error, 1)

	go func() { sent <- sockets.Pass(to, file) }()

	return sent
}

// A socket that one end passes on arrives as a connection to the same peer, and no more come once the sender closed.
func TestPass(t *testing.T) {
	t.Parallel()

	sender, receiver := socketPair(t)
	out := connection(t, sender)
	_ = sender.Close()

	passed, err := sockets.Passed(connection(t, receiver))
	if err != nil || passed == nil {
		panic(err)
	}

	t.Cleanup(func() { _ = passed.Close() })

	near, far := socketPair(t)

	sent := passing(out, near)

	got, err := passed.Accept()
	if err != nil || got == nil {
		panic(err)
	}

	defer func() { _ = got.Close() }()

	// Pass returns only now, when the descriptor has arrived.
	err = <-sent
	if err != nil {
		t.Fatal(err)
	}

	_, err = far.WriteString("hello")
	if err != nil {
		t.Fatal(err)
	}

	read := make([]byte, len("hello"))

	_, err = io.ReadFull(got, read)
	if err != nil || string(read) != "hello" {
		t.Fatalf("read %q, %v over the passed socket", read, err)
	}

	_ = out.Close()

	_, err = passed.Accept()
	if !errors.Is(err, io.EOF) {
		t.Errorf("after the sender closed, Accept returned %v", err)
	}
}

// Bytes without a socket, a file that's no socket, and a connection that carries no descriptors are all refused.
func TestPassRefuses(t *testing.T) {
	t.Parallel()

	sender, receiver := socketPair(t)
	out := connection(t, sender)

	passed, err := sockets.Passed(connection(t, receiver))
	if err != nil || passed == nil || passed.Addr() == nil {
		panic(err)
	}

	_, err = out.Write([]byte("x"))
	if err != nil {
		t.Fatal(err)
	}

	got, err := passed.Accept()
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("a byte without a socket gave %v, %v", got, err)
	}

	file, err := os.CreateTemp(t.TempDir(), "passed")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = file.Close() }()

	sent := passing(out, file)

	got, err = passed.Accept()
	if err == nil {
		t.Errorf("took a file for a connection: %v", got)
	}

	err = <-sent
	if err != nil {
		t.Fatal(err)
	}
}

// Nothing arrives after Close, nothing can be passed to a closed end, and a pipe in memory carries no descriptors.
func TestPassNeedsAnOpenUnixSocket(t *testing.T) {
	t.Parallel()

	sender, receiver := socketPair(t)
	out := connection(t, sender)

	passed, err := sockets.Passed(connection(t, receiver))
	if err != nil || passed == nil {
		panic(err) // nilaway doesn't know that t.Fatal ends the test.
	}

	file, _ := socketPair(t)

	_ = passed.Close()
	_ = receiver.Close() // the other copy of that end

	_, err = passed.Accept()
	if err == nil {
		t.Error("accepted after Close")
	}

	err = sockets.Pass(out, file)
	if err == nil {
		t.Error("passed to a closed end")
	}

	plain, other := net.Pipe()
	defer func() { _, _ = plain.Close(), other.Close() }()

	_, err = sockets.Passed(plain)
	if !errors.Is(err, os.ErrInvalid) || !errors.Is(sockets.Pass(plain, file), os.ErrInvalid) {
		t.Error("a pipe in memory carries no descriptors")
	}
}
