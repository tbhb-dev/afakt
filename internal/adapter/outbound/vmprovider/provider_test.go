// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor protocol.

import (
	"net"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

func TestSignalRetriesUnregisteredProcess(t *testing.T) {
	// Keep the socket path below the Unix address limit under Bazel.
	t.Setenv("TMPDIR", "/tmp")
	dir := t.TempDir()
	addr := &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: unixNet}

	listener, err := net.ListenUnix(unixNet, addr)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	handle := new(guest)
	handle.dir = dir
	handle.done = make(chan struct{})
	handle.key = make([]byte, control.KeySize)
	proc := &guestProcess{
		g: handle, execID: "exec", done: make(chan struct{}),
		conn: nil, exit: workload.Exit{Code: 0}, err: nil,
	}

	// ctr reports each of these until containerd has started the process.
	replies := []rpc.Frame{
		{Offset: 0, Kind: "error", Data: []byte("ctr: process does not exist: not found")},
		{Offset: 0, Kind: "error", Data: []byte("ctr: process not created: failed precondition")},
		{Offset: 0, Kind: doneFrame, Data: nil},
	}

	result := make(chan error, 1)
	go func() { result <- proc.Signal(workload.Kill) }()

	for _, reply := range replies {
		_ = listener.SetDeadline(time.Now().Add(stopLimit))

		conn, err := listener.AcceptUnix()
		if err != nil || conn == nil {
			t.Fatalf("expected another signal attempt: %v, result %v", err, <-result)

			return
		}

		control.Authenticate(conn, handle.key, func(conn net.Conn, _ byte) {
			_, err = rpc.Read(conn)
			if err == nil {
				err = rpc.Send(conn, reply)
			}
		})

		if err != nil {
			t.Fatal(err)
		}
	}

	err = <-result
	if err != nil {
		t.Fatal(err)
	}
}
