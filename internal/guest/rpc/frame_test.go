// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

func TestLimits(t *testing.T) {
	t.Parallel()

	var header [4]byte
	binary.BigEndian.PutUint32(header[:], 65541)

	_, err := rpc.Read(bytes.NewReader(header[:]))
	if !errors.Is(err, rpc.ErrSize) {
		t.Fatal(err)
	}
}

func sessions(t *testing.T) (rpc.Session, rpc.Session) {
	t.Helper()

	left, right := net.Pipe()

	return connected(t, left, right)
}

// connected starts the host's session on left and the guest's on right.
func connected(t *testing.T, left, right net.Conn) (rpc.Session, rpc.Session) {
	t.Helper()

	host, err := rpc.New(left, false)
	if err != nil {
		t.Fatal(err)
	}

	guest, err := rpc.New(right, true)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = host.Close(); _ = guest.Close() })

	return host, guest
}

func TestStalledHandler(t *testing.T) {
	t.Parallel()

	host, guest := sessions(t)
	started := make(chan struct{})

	done := make(chan struct{})
	defer close(done)

	go func() {
		_ = guest.Serve(func(net.Conn, string, rpc.Request) error {
			close(started)
			<-done

			return nil
		})
	}()

	var empty rpc.Request

	start := time.Now()

	conn, err := host.Call("Health", empty, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.Close() }()

	_, err = rpc.Read(conn)
	if err == nil {
		t.Fatal("stalled call succeeded")
	}

	select {
	case <-started:
	default:
		t.Fatal("handler never started")
	}

	if elapsed := time.Since(start); elapsed < time.Second || elapsed > 2*time.Second {
		t.Fatal(elapsed)
	}
}

func TestMissingHeader(t *testing.T) {
	t.Parallel()

	host, guest := sessions(t)

	go func() {
		_ = guest.Serve(func(net.Conn, string, rpc.Request) error {
			t.Error("dispatched without a header")

			return nil
		})
	}()

	start := time.Now()

	conn, err := host.OpenStream()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = conn.Close() }()

	err = conn.SetReadDeadline(start.Add(2 * time.Second))
	if err != nil {
		t.Fatal(err)
	}

	_, err = rpc.Read(conn)
	if !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}

	if elapsed := time.Since(start); elapsed < time.Second || elapsed > 2*time.Second {
		t.Fatal(elapsed)
	}
}

func TestWatchdog(t *testing.T) {
	t.Parallel()

	host, guest := sessions(t)

	done := make(chan struct{})
	defer close(done)

	go func() {
		_ = guest.Serve(func(_ net.Conn, op string, _ rpc.Request) error {
			if op == "Shutdown" {
				<-done
			}

			return nil
		})
	}()

	start := time.Now()

	err := host.Shutdown(time.Second)
	if err == nil {
		t.Fatal("ignored shutdown succeeded")
	}

	if elapsed := time.Since(start); elapsed < time.Second || elapsed > 2*time.Second {
		t.Fatal(elapsed)
	}
}

// A guest powers off after [rpc.Answer] returns, so it waits for the caller.
func TestAnswer(t *testing.T) {
	t.Parallel()

	caller, stream := net.Pipe()
	returned := make(chan struct{})

	go func() { rpc.Answer(stream); close(returned) }()

	reply, err := rpc.Read(caller)
	if err != nil || reply.Kind != "done" {
		t.Fatal(reply.Kind, err)
	}

	select {
	case <-returned:
		t.Fatal("returned before the caller closed")
	case <-time.After(100 * time.Millisecond):
	}

	_ = caller.Close()

	<-returned
}

// A command and a late clock may take longer than the second of other calls.
func TestLongExec(t *testing.T) {
	t.Parallel()

	host, guest := sessions(t)

	go func() {
		_ = guest.Serve(func(net.Conn, string, rpc.Request) error {
			time.Sleep(1100 * time.Millisecond)

			return nil
		})
	}()

	for _, operation := range []string{"Exec", "SyncClock"} {
		t.Run(operation, func(t *testing.T) {
			t.Parallel()

			var empty rpc.Request

			conn, err := host.Call(operation, empty, 3*time.Second)
			if err != nil {
				t.Fatal(err)
			}

			defer func() { _ = conn.Close() }()

			reply, err := rpc.Read(conn)
			if err != nil {
				t.Fatal(err)
			}

			if reply.Kind != "done" {
				t.Fatal(reply.Kind)
			}
		})
	}
}
