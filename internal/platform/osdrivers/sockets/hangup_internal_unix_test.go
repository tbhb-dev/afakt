// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets

import (
	"net"
	"syscall"
	"testing"
	"time"
)

// pair returns both ends of a Unix socket, and the server's descriptor.
func pair(t *testing.T) (*net.UnixConn, *net.UnixConn, syscall.RawConn) {
	t.Helper()

	address := &net.UnixAddr{Name: place(t), Net: unixNetwork}
	listener, err := net.ListenUnix(unixNetwork, address)
	check(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	far, err := net.DialUnix(unixNetwork, nil, address)
	check(t, err)
	t.Cleanup(func() { _ = far.Close() })

	near, err := listener.AcceptUnix()
	check(t, err)
	t.Cleanup(func() { _ = near.Close() })

	raw, err := near.SyscallConn()
	if err != nil || raw == nil {
		// A panic, because nilaway doesn't know that t.Fatal ends the test.
		panic(err)
	}

	return far, near, raw
}

// A client that still waits for its answer must not count as gone, also after it
// closed its writing half with bytes that nobody has read.
func TestHungUpKeepsAWaitingClient(t *testing.T) {
	t.Parallel()

	client, server, raw := pair(t)

	if HungUp(raw) {
		t.Error("an open client hung up")
	}

	_, err := client.Write([]byte("stop"))
	if err == nil {
		err = client.CloseWrite()
	}

	if err != nil {
		t.Fatal(err)
	}

	if HungUp(raw) {
		t.Error("a half-closed client hung up")
	}

	got := make([]byte, len("stop"))

	_, err = server.Read(got)
	if err != nil || string(got) != "stop" {
		t.Errorf("after HungUp, read %q, %v; want the client's bytes", got, err)
	}
}

func TestHungUpSeesAClosedClient(t *testing.T) {
	t.Parallel()

	client, _, raw := pair(t)

	err := client.Close()
	if err != nil {
		t.Fatal(err)
	}

	for deadline := time.Now().Add(10 * time.Second); !HungUp(raw); {
		if time.Now().After(deadline) {
			t.Fatal("a closed client didn't hang up")
		}

		time.Sleep(time.Millisecond)
	}
}

func TestHungUpOfAClosedSocket(t *testing.T) {
	t.Parallel()

	_, server, raw := pair(t)

	err := server.Close()
	if err != nil {
		t.Fatal(err)
	}

	if !HungUp(raw) {
		t.Error("a socket that's closed on this side didn't hang up")
	}
}
