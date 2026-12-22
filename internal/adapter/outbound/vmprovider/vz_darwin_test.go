// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise the private boot listener.

import (
	"errors"
	"net"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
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

// The launching owner can stop a boot it hasn't adopted. A shutdown that's
// waiting on the guest doesn't block a kill.
func TestAuthorityDuringBoot(t *testing.T) {
	t.Parallel()

	owner := workload.Owner{WorkloadID: "workload", Generation: 1}
	fence := &authority{owner: owner}
	local, remote := net.Pipe()

	t.Cleanup(func() { _ = local.Close(); _ = remote.Close() })

	go func() {
		var reply [1]byte
		for {
			if _, err := remote.Read(reply[:]); err != nil {
				return
			}
		}
	}()

	if !fence.apply(local, [1]byte{'S'}, owner) || !fence.apply(local, [1]byte{'K'}, owner) {
		t.Fatal("the launching owner couldn't stop the boot")
	}

	adopting := &authority{owner: owner}
	adopting.apply(local, [1]byte{'B'}, owner)

	if !adopting.adopted {
		t.Fatal("the launching owner couldn't adopt")
	}
}

func TestHaltReportsTheSync(t *testing.T) {
	t.Parallel()

	for saved, want := range map[bool]byte{true: savedResult, false: 'u'} {
		stopping := newHalt()
		local, remote := net.Pipe()

		go stopping.request(false, local)

		<-stopping.stopped.Done()

		go stopping.settle(saved)

		var reply [1]byte

		_, err := remote.Read(reply[:])
		if err != nil || reply[0] != want || stopping.forced.Err() != nil {
			t.Fatalf("saved %v: %q, %v", saved, reply, err)
		}

		_ = local.Close()
		_ = remote.Close()
	}
}
