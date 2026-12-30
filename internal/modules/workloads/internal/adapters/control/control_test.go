// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
)

var errAccept = errors.New("injected accept error")

type failingListener struct {
	net.Listener

	done        <-chan struct{}
	connections chan net.Conn
	failed      bool
}

func (l *failingListener) Accept() (net.Conn, error) {
	if !l.failed {
		l.failed = true

		return nil, errAccept
	}

	select {
	case conn := <-l.connections:
		return conn, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func TestControlAuthentication(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		listener := &failingListener{
			Listener: nil, done: ctx.Done(), connections: make(chan net.Conn), failed: false,
		}

		key := make([]byte, control.KeySize)

		_, err := rand.Read(key)
		if err != nil {
			t.Fatal(err)
		}

		var log bytes.Buffer

		go control.Accept(ctx, listener, key, &log,
			func(conn net.Conn, opcode byte) {
				_, _ = conn.Write([]byte{opcode})
			})

		// An incomplete request must not delay the authenticated connection.
		stalled := dialControl(t, listener)
		defer func() { _ = stalled.Close() }()

		authorized := dialControl(t, listener)
		defer func() { _ = authorized.Close() }()

		request := append(bytes.Clone(key), 'R')

		_, err = authorized.Write(request)
		if err != nil {
			t.Fatal(err)
		}

		var reply [1]byte

		_, err = io.ReadFull(authorized, reply[:])
		if err != nil || reply[0] != 'R' {
			t.Fatal("authenticated control request failed", err)
		}

		if !strings.Contains(log.String(), errAccept.Error()) {
			t.Fatal("accept error was not logged")
		}

		request[0] ^= 1

		wrong := dialControl(t, listener)
		defer func() { _ = wrong.Close() }()

		_, err = wrong.Write(request)
		if err != nil {
			t.Fatal(err)
		}

		requireControlClosed(t, wrong, stalled)
	})
}

// A connection that doesn't send a whole request is closed after one second, and however
// many there are, none delays a client that has the key.
func TestControlSilentConnections(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		listener := &failingListener{
			Listener: nil, done: ctx.Done(), connections: make(chan net.Conn), failed: true,
		}
		key := make([]byte, control.KeySize)

		go control.Accept(ctx, listener, key, io.Discard,
			func(conn net.Conn, opcode byte) {
				_, _ = conn.Write([]byte{opcode})
			})

		start := time.Now()
		silent := make([]net.Conn, 0, 200)

		for range cap(silent) {
			conn := dialControl(t, listener)
			defer func() { _ = conn.Close() }()

			silent = append(silent, conn)
		}

		// The key without the opcode isn't a whole request.
		partial := dialControl(t, listener)
		defer func() { _ = partial.Close() }()

		client := dialControl(t, listener)
		defer func() { _ = client.Close() }()

		var reply [1]byte

		_, err := partial.Write(key)
		if err == nil {
			_, err = client.Write(append(bytes.Clone(key), 'R'))
		}

		if err == nil {
			_, err = io.ReadFull(client, reply[:])
		}

		if err != nil || reply[0] != 'R' || time.Since(start) != 0 {
			t.Fatalf("the client with the key after %v: %v", time.Since(start), err)
		}

		requireControlClosed(t, append(silent, partial)...)

		if took := time.Since(start); took != time.Second {
			t.Fatalf("closed after %v, want one second", took)
		}
	})
}

func requireControlClosed(t *testing.T, connections ...net.Conn) {
	t.Helper()

	var reply [1]byte

	for _, conn := range connections {
		_, err := conn.Read(reply[:])
		if !errors.Is(err, io.EOF) {
			t.Fatal("unauthenticated connection was not closed", err)
		}
	}
}

func dialControl(t *testing.T, listener *failingListener) net.Conn {
	t.Helper()

	conn, server := net.Pipe()
	select {
	case listener.connections <- server:
	case <-time.After(500 * time.Millisecond):
		_ = conn.Close()
		_ = server.Close()

		t.Fatal("control listener did not accept the next connection")
	}

	err := conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err != nil {
		_ = conn.Close()

		t.Fatal(err)
	}

	return conn
}
