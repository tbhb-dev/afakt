// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets_test

import (
	"errors"
	"net"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/osdrivers/sockets"
)

// The errortype analyzer needs this to check errors.Is with an Errno.
var _ error = syscall.Errno(0)

func TestListenPair(t *testing.T) {
	t.Parallel()

	packets, listener, err := sockets.ListenPair(t.Context(), "127.0.0.1:0")
	if err != nil || packets == nil || listener == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() {
		_ = packets.Close()
		_ = listener.Close()
	})

	if packets.LocalAddr().String() != listener.Addr().String() {
		t.Fatalf("UDP %s != TCP %s", packets.LocalAddr(), listener.Addr())
	}
}

func TestListenPairErrors(t *testing.T) {
	t.Parallel()

	_, _, err := sockets.ListenPair(t.Context(), "invalid")
	if err == nil || !strings.Contains(err.Error(), "listen for DNS over UDP") {
		t.Fatalf("invalid address: got %v", err)
	}

	for range 20 {
		if tryTCPConflict(t) {
			return
		}
	}

	t.Fatal("could not trigger TCP bind failure after UDP bind")
}

func tryTCPConflict(t *testing.T) bool {
	t.Helper()

	var config net.ListenConfig

	occupied, listenErr := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if listenErr != nil || occupied == nil {
		t.Fatal(listenErr)

		return false
	}

	packets, listener, pairErr := sockets.ListenPair(t.Context(), occupied.Addr().String())
	_ = occupied.Close()

	if pairErr == nil {
		closeBoth(packets, listener)
		t.Fatalf("expected TCP conflict on %s", occupied.Addr())
	}

	return strings.Contains(pairErr.Error(), "listen for DNS over TCP") &&
		errors.Is(pairErr, syscall.EADDRINUSE)
}

func closeBoth(packets net.PacketConn, listener net.Listener) {
	if packets != nil {
		_ = packets.Close()
	}

	if listener != nil {
		_ = listener.Close()
	}
}
