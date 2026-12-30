// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package sockets_test

import (
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// pair returns both ends of a Unix socket, and the server's descriptor.
func pair(t *testing.T) (*net.UnixConn, *net.UnixConn, syscall.RawConn) {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "hup") //nolint:usetesting // t.TempDir is too long.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", filepath.Join(dir, "s"))
	client, server := ends(t, listener, err)
	t.Cleanup(func() { _, _, _ = client.Close(), server.Close(), listener.Close() })

	near, isNear := server.(*net.UnixConn)
	far, isFar := client.(*net.UnixConn)

	if !isNear || !isFar {
		t.Fatalf("got %T and %T", server, client)
	}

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

	if sockets.HungUp(raw) {
		t.Error("an open client hung up")
	}

	_, err := client.Write([]byte("stop"))
	if err == nil {
		err = client.CloseWrite()
	}

	if err != nil {
		t.Fatal(err)
	}

	if sockets.HungUp(raw) {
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

	for deadline := time.Now().Add(10 * time.Second); !sockets.HungUp(raw); {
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

	if !sockets.HungUp(raw) {
		t.Error("a socket that's closed on this side didn't hang up")
	}
}
