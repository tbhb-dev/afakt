// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise the private control protocol.

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	listener := &failingListener{
		Listener: nil, done: ctx.Done(), connections: make(chan net.Conn), failed: false,
	}

	key := make([]byte, keySize)

	_, err := rand.Read(key)
	if err != nil {
		t.Fatal(err)
	}

	var log bytes.Buffer

	go acceptControl(ctx, listener, key, &log,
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
}

// Connections without a key can hold only pendingLimit slots, and each slot
// comes free at the read deadline.
func TestControlPendingLimit(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	listener := &failingListener{
		Listener: nil, done: ctx.Done(), connections: make(chan net.Conn), failed: true,
	}
	key := make([]byte, keySize)

	go acceptControl(ctx, listener, key, io.Discard,
		func(conn net.Conn, opcode byte) {
			_, _ = conn.Write([]byte{opcode})
		})

	start := time.Now()

	// One more than the limit: the listener holds it while it waits for a slot.
	for range pendingLimit + 1 {
		stalled := dialControl(t, listener)
		defer func() { _ = stalled.Close() }()
	}

	client, server := net.Pipe()
	defer func() { _ = client.Close() }()
	defer func() { _ = server.Close() }()

	select {
	case listener.connections <- server:
	case <-time.After(3 * time.Second):
		t.Fatal("no slot came free")
	}

	if time.Since(start) < time.Second {
		t.Fatal("accepted beyond the pending limit")
	}

	err := client.SetDeadline(time.Now().Add(3 * time.Second))
	if err == nil {
		_, err = client.Write(append(bytes.Clone(key), 'R'))
	}

	var reply [1]byte

	if err == nil {
		_, err = io.ReadFull(client, reply[:])
	}

	if err != nil || reply[0] != 'R' {
		t.Fatal("authenticated control request failed", err)
	}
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

func TestControlKeyAdoption(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var plan boot

	plan.Key = make([]byte, keySize)

	_, err := rand.Read(plan.Key)
	if err != nil {
		t.Fatal(err)
	}

	err = writeBoot(dir, plan)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(dir, "spec"))
	if err != nil || info == nil {
		t.Errorf("boot record: %v", err)

		return
	}

	if info.Mode().Perm() != privateFile {
		t.Fatal("boot record is not private")
	}

	var handle guest

	request := plan
	request.Key = nil

	err = handle.adoptKey(dir, request)
	if err != nil || !bytes.Equal(handle.key, plan.Key) {
		t.Fatal("control key was not recovered", err)
	}

	request.Spec.ImageRef = "different"
	if !errors.Is(handle.adoptKey(dir, request), os.ErrExist) {
		t.Fatal("adopted a different boot record")
	}
}
