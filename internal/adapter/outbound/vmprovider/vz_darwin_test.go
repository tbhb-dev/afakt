// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise the private boot listener.

import (
	"errors"
	"net"
	"testing"
	"time"
)

func TestAcceptGuest(t *testing.T) {
	t.Parallel()

	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil || listener == nil {
		t.Fatalf("listen: %v", err)

		return
	}
	defer func() { _ = listener.Close() }()

	client, err := new(net.Dialer).DialContext(t.Context(), "tcp4", listener.Addr().String())
	if err != nil || client == nil {
		t.Fatalf("dial: %v", err)

		return
	}
	defer func() { _ = client.Close() }()

	conn, err := acceptGuest(listener, time.Second)
	if err != nil || conn == nil {
		t.Fatalf("accept: %v", err)

		return
	}
	defer func() { _ = conn.Close() }()

	_ = listener.SetDeadline(time.Now().Add(time.Second))
	_, err = listener.Accept()
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("boot listener is still open: %v", err)
	}

	if err = conn.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}

	var received [1]byte
	if _, err = conn.Read(received[:]); err != nil || received[0] != 1 {
		t.Fatalf("accepted connection failed: %v, %v", received, err)
	}
}

func TestAcceptGuestTimeout(t *testing.T) {
	t.Parallel()

	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil || listener == nil {
		t.Fatalf("listen: %v", err)

		return
	}
	defer func() { _ = listener.Close() }()

	conn, err := acceptGuest(listener, time.Millisecond)
	if conn != nil || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("boot timeout: %v, %v", conn, err)
	}
}
