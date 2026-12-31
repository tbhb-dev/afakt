// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin && cgo

package vz_test

import (
	"errors"
	"io"
	"net"
	"os"
	"reflect"
	"syscall"
	"testing"
	"time"

	binding "github.com/Code-Hex/vz/v4"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/macos/vz"
)

// The answer depends on the Mac, but a refusal names what's missing.
func TestCheckHost(t *testing.T) {
	t.Parallel()

	var driver vz.Driver

	err := driver.CheckHost(t.Context())
	if err != nil && !errors.Is(err, vz.ErrUnavailable) {
		t.Errorf("CheckHost() = %v; want nil or %v", err, vz.ErrUnavailable)
	}
}

// A negative size would wrap around to a huge one.
func TestStartRefusesSize(t *testing.T) {
	t.Parallel()

	for _, spec := range []workloads.Machine{
		{VCPUs: -1, MemoryBytes: 1 << 30},
		{VCPUs: 1, MemoryBytes: -1},
	} {
		var driver vz.Driver

		vm, err := driver.Start(t.Context(), spec)
		if vm != nil || !errors.Is(err, os.ErrInvalid) {
			t.Fatalf("%+v: %v, %v", spec, vm, err)
		}
	}
}

// TestGuestFileUsesVZRawConn detects a VZ library change of the raw socket
// field and exercises the descriptor after the original socket closes.
func TestGuestFileUsesVZRawConn(t *testing.T) {
	t.Parallel()

	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	end := os.NewFile(uintptr(fds[0]), "socket")
	peer := os.NewFile(uintptr(fds[1]), "peer")
	defer func() { _ = peer.Close() }()

	parent, err := net.FileConn(end)
	_ = end.Close()
	if err != nil || parent == nil {
		t.Fatal(err)

		return
	}
	defer func() { _ = parent.Close() }()

	socket := new(binding.VirtioSocketConnection)
	raw := reflect.ValueOf(socket).Elem().FieldByName("rawConn")
	if !raw.IsValid() || raw.Type() != reflect.TypeFor[net.Conn]() {
		t.Fatal("VZ changed VirtioSocketConnection.rawConn")
	}
	reflect.NewAt(raw.Type(), raw.Addr().UnsafePointer()).Elem().Set(reflect.ValueOf(parent))

	copy, err := vz.GuestFile(socket)
	if err != nil || copy == nil {
		t.Fatal(err)

		return
	}
	defer func() { _ = copy.Close() }()
	_ = socket.Close()

	conn, err := net.FileConn(copy)
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}
	defer func() { _ = conn.Close() }()

	peerConn, err := net.FileConn(peer)
	if err != nil || peerConn == nil {
		t.Fatal(err)

		return
	}
	defer func() { _ = peerConn.Close() }()

	// A real socket must remain usable after the original descriptor closes.
	deadline := time.Now().Add(time.Second)
	if err := errors.Join(conn.SetDeadline(deadline), peerConn.SetDeadline(deadline)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(peerConn, "guest"); err != nil {
		t.Fatal(err)
	}
	received := make([]byte, 5)
	if _, err := io.ReadFull(conn, received); err != nil || string(received) != "guest" {
		t.Fatalf("the inherited socket did not transfer the test bytes: %v", err)
	}
}
