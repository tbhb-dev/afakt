// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider //nolint:testpackage // Exercise the private supervisor protocol.

import (
	"crypto/rand"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

func TestOwnerProtocol(t *testing.T) {
	// Keep the socket path below the Unix address limit under Bazel.
	t.Setenv("TMPDIR", "/tmp")
	dir := t.TempDir()
	addr := &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: "unix"}

	listener, err := net.ListenUnix("unix", addr)
	if err != nil || listener == nil {
		t.Errorf("listen: %v", err)

		return
	}

	defer func() { _ = listener.Close() }()

	fence := new(authority)
	fence.owner = workload.Owner{WorkloadID: "workload", Generation: 1}
	var stops int

	stop := func(bool, net.Conn) { stops++ }

	handle := new(guest)
	handle.dir = dir
	handle.done = make(chan struct{})
	handle.key = make([]byte, control.KeySize)

	_, err = rand.Read(handle.key)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		owner workload.Owner
		op    byte
		want  error
	}{
		{workload.Owner{WorkloadID: "other", Generation: 2}, 'B', workload.ErrStopped},
		{workload.Owner{WorkloadID: "other", Generation: 1}, 'K', workload.ErrStopped},
		{workload.Owner{WorkloadID: "workload", Generation: 2}, 'B', nil},
	} {
		handle.owner = test.owner
		_ = listener.SetDeadline(time.Now().Add(stopLimit))

		result := make(chan error, 1)
		go func() { result <- handle.authorize(t.Context(), test.op) }()

		conn, err := listener.AcceptUnix()
		if err != nil || conn == nil {
			t.Errorf("accept owner connection: %v", err)

			return
		}

		control.Authenticate(conn, handle.key, func(conn net.Conn, opcode byte) {
			handleRequest(conn, opcode, rpc.Session{}, stop, fence, nil)
		})

		err = <-result
		if !errors.Is(err, test.want) {
			t.Fatalf("%c with %+v: got %v, want %v", test.op, test.owner, err, test.want)
		}
	}

	if fence.owner != handle.owner || fence.stopping || stops != 0 {
		t.Fatal("wrong workload changed supervisor authority")
	}
}
