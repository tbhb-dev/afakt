// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets_test

import (
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// A descriptor of a socket becomes a connection to the same peer, and any other one is refused.
func TestInherited(t *testing.T) {
	t.Parallel()

	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}

	// Inherited closes the descriptor that it gets, so no one else may hold it.
	conn, err := sockets.Inherited(uintptr(pair[0]), "test")
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = conn.Close() }()
	defer func() { _ = syscall.Close(pair[1]) }()

	_, err = conn.Write([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}

	got := make([]byte, 5)

	_, err = syscall.Read(pair[1], got)
	if err != nil || string(got) != "hello" {
		t.Fatalf("got %q and %v", got, err)
	}

	var ends [2]int

	err = syscall.Pipe(ends[:])
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _, _ = syscall.Close(ends[0]), syscall.Close(ends[1]) }()

	_, err = sockets.Inherited(uintptr(ends[0]), "test")
	if err == nil {
		t.Error("took a pipe for a connection")
	}

	staysOpen(t, ends)
}

// Safety: a refused descriptor stays open, because it can be the runtime's own.
func staysOpen(t *testing.T, pipe [2]int) {
	t.Helper()

	_, err := syscall.Write(pipe[1], []byte("x"))
	if err == nil {
		_, err = syscall.Read(pipe[0], make([]byte, 1))
	}

	if err != nil {
		t.Errorf("the refused descriptor was closed: %v", err)
	}
}
